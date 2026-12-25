package service

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
)

// csvWriter 写出供表格软件打开的 CSV。
type csvWriter struct{ *csv.Writer }

// newCSV 先写 BOM，否则 Excel 会用本地编码打开。
func newCSV(w io.Writer) (csvWriter, error) {
	_, err := io.WriteString(w, "\ufeff")
	return csvWriter{csv.NewWriter(w)}, err
}

// row 写入一行。
func (w csvWriter) row(cells ...string) error {
	for i, cell := range cells {
		if startsFormula(cell) {
			cells[i] = "'" + cell
		}
	}
	return w.Write(cells)
}

// finish 发出缓冲的内容并返回此前的写入错误。
func (w csvWriter) finish() error {
	w.Flush()
	return w.Error()
}

// startsFormula 判断表格软件是否会把内容当作公式执行，全角符号在部分语言的 Excel 中同样有效。
func startsFormula(s string) bool {
	return s != "" && strings.ContainsRune("=+-@\t\r\n＝＋－＠", []rune(s)[0])
}

func csvMoney(cents int64) string {
	return strconv.FormatInt(cents/100, 10) + "." + strconv.Itoa(int(cents%100/10)) + strconv.Itoa(int(cents%10))
}

func csvGigabytes(bytes int64) string { return strconv.FormatFloat(float64(bytes)/(1<<30), 'f', 2, 64) }

// csvTime 按服务器时区显示时间，nil 显示为 empty。
func csvTime(t *time.Time, empty string) string {
	if t == nil {
		return empty
	}
	return t.Local().Format(time.DateTime)
}
