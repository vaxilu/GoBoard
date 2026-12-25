// Package queue 通过 RabbitMQ 暂存消息，由后台成批处理，用于分散集中到达的写入。
//
// 处理前先确认消息，因此一条消息最多处理一次：程序在处理途中崩溃时丢失这一批，但不会重复。
package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	// ErrUnavailable 表示消息没有进入队列，由调用方自行处理。
	ErrUnavailable = errors.New("队列不可用")
	// ErrUnconfirmed 表示没有得到确认，消息可能已在队列中，再次处理可能重复。
	ErrUnconfirmed = errors.New("队列没有确认收到消息")

	errClosed = errors.New("连接已断开")
)

const (
	// maxQueueBytes 是积压的上限，达到后拒绝新消息，不丢弃已有的
	maxQueueBytes = 1 << 30
	// 一批满足任一条件即开始处理：达到条数、达到字节数、从收到第一条起已等待 batchWait
	maxBatch      = 200
	maxBatchBytes = 256 << 10
	batchWait     = time.Second

	dialTimeout    = 5 * time.Second
	writeTimeout   = 5 * time.Second
	confirmTimeout = 5 * time.Second
	heartbeat      = 10 * time.Second
	reconnectDelay = 3 * time.Second
	inspectEvery   = 5 * time.Second
)

// Queue 是一个持久的队列，零值表示没有启用。
type Queue struct {
	url, name string

	// 发布期间持有读锁，因此取得写锁后没有等待确认的消息，可以安全断开
	mu        sync.RWMutex
	publisher *amqp.Channel

	consuming atomic.Bool
	waiting   atomic.Int64
	// batchSize、batchSince 是处理中的一批的条数，以及其中第一条的发布时间（Unix 秒）
	batchSize, batchSince atomic.Int64
}

// Configure 设置 RabbitMQ 的地址和队列名，在 Run 之前调用。地址为空时不启用。
func (q *Queue) Configure(url, name string) { q.url, q.name = url, name }

// Status 是队列的状况。
type Status struct {
	Enabled bool
	// Connected 表示发布和处理都正常
	Connected bool
	// Messages 是还没有处理完的消息数
	Messages int64
	// Delay 是处理中的消息从发布起经过的时间
	Delay time.Duration
}

func (q *Queue) Status() Status {
	q.mu.RLock()
	connected := q.publisher != nil && q.consuming.Load()
	q.mu.RUnlock()
	s := Status{Enabled: q.url != "", Connected: connected, Messages: q.waiting.Load() + q.batchSize.Load()}
	if since := q.batchSince.Load(); since > 0 {
		s.Delay = max(0, time.Since(time.Unix(since, 0)))
	}
	return s
}

// Publish 发布一条消息，RabbitMQ 确认保存后返回 nil。
func (q *Queue) Publish(ctx context.Context, body []byte) error {
	q.mu.RLock()
	defer q.mu.RUnlock()
	ch := q.publisher
	if ch == nil {
		return ErrUnavailable
	}
	confirmation, err := ch.PublishWithDeferredConfirm("", q.name, false, false, amqp.Publishing{
		DeliveryMode: amqp.Persistent, Timestamp: time.Now(), Body: body,
	})
	if err != nil {
		return fmt.Errorf("%w：%w", ErrUnavailable, err)
	}
	ctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	accepted, err := confirmation.WaitContext(ctx)
	switch {
	case accepted:
		return nil
	// 连接断开时，等待中的确认也会得到否定的结果
	case err != nil || ch.IsClosed():
		return ErrUnconfirmed
	default:
		return fmt.Errorf("%w：队列已满", ErrUnavailable)
	}
}

// Run 保持连接并成批处理消息，ctx 结束后处理完手上的一批再返回，其余留在队列中。
// 发布和处理使用不同的连接：RabbitMQ 资源不足时会暂停发布消息的连接，此时仍可以处理积压。
func (q *Queue) Run(ctx context.Context, handle func(ctx context.Context, bodies [][]byte)) {
	if q.url == "" {
		return
	}
	var running sync.WaitGroup
	running.Go(func() { q.keep(ctx, "发布", q.publish) })
	running.Go(func() {
		q.keep(ctx, "处理", func(ctx context.Context, conn *amqp.Connection, ch *amqp.Channel, ready func()) error {
			return q.consume(ctx, conn, ch, ready, handle)
		})
	})
	running.Wait()
}

type session func(ctx context.Context, conn *amqp.Connection, ch *amqp.Channel, ready func()) error

// keep 连接并执行 run，断开后重新连接。连续失败时只记录第一次。
func (q *Queue) keep(ctx context.Context, purpose string, run session) {
	failing := false
	for ctx.Err() == nil {
		err := q.connect(ctx, run, func() {
			slog.Info("已连接队列", "purpose", purpose)
			failing = false
		})
		if ctx.Err() != nil {
			return
		}
		if !failing {
			slog.Error("队列连接断开", "purpose", purpose, "err", err)
			failing = true
		}
		select {
		case <-ctx.Done():
		case <-time.After(reconnectDelay):
		}
	}
}

func (q *Queue) connect(ctx context.Context, run session, ready func()) error {
	dial := amqp.DefaultDial(dialTimeout)
	conn, err := amqp.DialConfig(q.url, amqp.Config{Heartbeat: heartbeat, Dial: func(network, addr string) (net.Conn, error) {
		conn, err := dial(network, addr)
		if err != nil {
			return nil, err
		}
		return deadlineConn{conn}, nil
	}})
	if err != nil {
		return err
	}
	defer func() { _ = conn.CloseDeadline(time.Now().Add(writeTimeout)) }()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	// 仲裁队列在写入磁盘后才确认
	_, err = ch.QueueDeclare(q.name, true, false, false, false, amqp.Table{
		amqp.QueueTypeArg: amqp.QueueTypeQuorum, amqp.QueueMaxLenBytesArg: int64(maxQueueBytes), amqp.QueueOverflowArg: amqp.QueueOverflowRejectPublish,
	})
	if err != nil {
		return err
	}
	return run(ctx, conn, ch, ready)
}

// deadlineConn 限制每次写入的时间，否则网络中断或 RabbitMQ 停止读取时，发布会一直阻塞。
type deadlineConn struct{ net.Conn }

func (c deadlineConn) Write(b []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(b)
}

func (q *Queue) setPublisher(ch *amqp.Channel) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.publisher = ch
}

func (q *Queue) publish(ctx context.Context, conn *amqp.Connection, ch *amqp.Channel, ready func()) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	blocked := conn.NotifyBlocked(make(chan amqp.Blocking, 1))
	q.setPublisher(ch)
	defer q.setPublisher(nil)
	ready()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-closed:
			if err == nil {
				return errClosed
			}
			return err
		case b, ok := <-blocked:
			switch {
			case !ok:
				blocked = nil
			case b.Active:
				slog.Warn("RabbitMQ 资源不足，暂停使用队列", "reason", b.Reason)
				q.setPublisher(nil)
			default:
				q.setPublisher(ch)
			}
		}
	}
}

func (q *Queue) consume(ctx context.Context, conn *amqp.Connection, ch *amqp.Channel, ready func(), handle func(context.Context, [][]byte)) error {
	// 处理一批期间预取下一批
	if err := ch.Qos(maxBatch, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(q.name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	monitor, err := conn.Channel()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go q.inspect(ctx, monitor)
	q.consuming.Store(true)
	defer q.consuming.Store(false)
	ready()
	for {
		batch, err := q.nextBatch(ctx, deliveries)
		if err != nil {
			return err
		}
		if err := batch[len(batch)-1].Ack(true); err != nil {
			return err
		}
		// 确认没有回应，用同一通道上有回应的请求证明它已送达，否则断线后这一批会重新投递
		if err := ch.Qos(maxBatch, 0, false); err != nil {
			return err
		}
		bodies := make([][]byte, len(batch))
		for i, d := range batch {
			bodies[i] = d.Body
		}
		q.batchSize.Store(int64(len(batch)))
		q.batchSince.Store(batch[0].Timestamp.Unix())
		handle(ctx, bodies)
		q.batchSize.Store(0)
		q.batchSince.Store(0)
	}
}

// inspect 定期读取排队数量。
func (q *Queue) inspect(ctx context.Context, ch *amqp.Channel) {
	ticker := time.NewTicker(inspectEvery)
	defer ticker.Stop()
	for {
		state, err := ch.QueueDeclarePassive(q.name, true, false, false, false, nil)
		if err != nil {
			return
		}
		q.waiting.Store(int64(state.Messages))
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// nextBatch 取出一批消息，至少有一条。返回错误时，已取出的消息没有确认，会重新投递。
func (*Queue) nextBatch(ctx context.Context, deliveries <-chan amqp.Delivery) ([]amqp.Delivery, error) {
	var batch []amqp.Delivery
	var timeout <-chan time.Time
	for size := 0; len(batch) < maxBatch && size < maxBatchBytes; {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return nil, errClosed
			}
			if batch == nil {
				timeout = time.After(batchWait)
			}
			batch = append(batch, d)
			size += len(d.Body)
		case <-timeout:
			return batch, nil
		}
	}
	return batch, nil
}
