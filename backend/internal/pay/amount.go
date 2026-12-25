package pay

import (
	"math/big"
	"regexp"

	"golang.org/x/text/currency"

	"goboard/internal/httpx"
)

var (
	currencyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9.]{2,11}$`)
	amountPattern   = regexp.MustCompile(`^\d{1,15}(\.\d{1,18})?$`)
	ratePattern     = regexp.MustCompile(`^\d{1,9}(\.\d{1,12})?$`)
)

var hundred = big.NewRat(100, 1)

// cryptoDigits 是加密货币金额的小数位数。
const cryptoDigits = 8

// parseAmount 只接受普通的十进制写法，不接受 big.Rat 支持的分数和科学计数法。
func parseAmount(s string) (*big.Rat, bool) {
	if !amountPattern.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// ValidateRate 检查汇率，空串表示不需要换算。
func ValidateRate(s string) error {
	if s == "" {
		return nil
	}
	if rate, ok := new(big.Rat).SetString(s); !ratePattern.MatchString(s) || !ok || rate.Sign() <= 0 {
		return httpx.Invalid("汇率应为大于 0 的数字，最多 12 位小数")
	}
	return nil
}

// digits 返回货币的小数位数。
func digits(code string) int {
	unit, err := currency.ParseISO(code)
	if err != nil {
		return cryptoDigits
	}
	scale, _ := currency.Standard.Rounding(unit)
	return scale
}

// Convert 把以分计的站点金额按汇率换算成 code 的金额。不能整除时向上取整，避免少收。
func Convert(cents int64, rate, code string) string {
	n := digits(code)
	v := new(big.Rat).SetFrac64(cents, 100)
	if rate != "" {
		r, _ := new(big.Rat).SetString(rate)
		v.Mul(v, r)
	}
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
	v.Mul(v, scale)
	units, rest := new(big.Int).QuoRem(v.Num(), v.Denom(), new(big.Int))
	if rest.Sign() > 0 {
		units.Add(units, big.NewInt(1))
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(units), scale).FloatString(n)
}

// Restore 把实付金额按发起支付时的比例还原成分：请求 charge 时对应 cents。
// 与 charge 相等时正好为 cents，否则向下取整。金额无法识别或超出范围时返回 false。
func Restore(paid, charge string, cents int64) (int64, bool) {
	p, ok1 := parseAmount(paid)
	c, ok2 := parseAmount(charge)
	if !ok1 || !ok2 || c.Sign() <= 0 {
		return 0, false
	}
	p.Mul(p, new(big.Rat).SetInt64(cents)).Quo(p, c)
	out := new(big.Int).Quo(p.Num(), p.Denom())
	return out.Int64(), out.IsInt64()
}

// SameAmount 判断两个金额是否相等，忽略末尾的 0。
func SameAmount(a, b string) bool {
	x, ok1 := parseAmount(a)
	y, ok2 := parseAmount(b)
	return ok1 && ok2 && x.Cmp(y) == 0
}
