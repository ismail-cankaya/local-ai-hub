package tools

import (
	"errors"
	"math"
	"math/big"
	"strings"
	"unicode"
)

var errExpression = errors.New("ifade okunamadı; yalnızca sayı, + - * / % ^, ayraç ve sqrt kullan")

const (
	maxExpression = 300
	maxPower      = 1000
)

// Calculate dört işlemi kesirlerle, yuvarlama hatası olmadan yapar.
func Calculate(expression string) (string, error) {
	if len(expression) > maxExpression {
		return "", errExpression
	}
	p := &parser{in: []rune(strings.NewReplacer("×", "*", "÷", "/", "−", "-", "**", "^").Replace(expression))}
	v, err := p.sum()
	if err == nil && p.peek() != 0 {
		err = errExpression
	}
	if err != nil {
		return "", err
	}
	if v.IsInt() {
		return v.Num().String(), nil
	}
	text := v.FloatString(10)
	text = strings.TrimRight(text, "0")
	return strings.TrimRight(text, "."), nil
}

type parser struct {
	in    []rune
	at    int
	depth int
}

func (p *parser) peek() rune {
	for p.at < len(p.in) && unicode.IsSpace(p.in[p.at]) {
		p.at++
	}
	if p.at == len(p.in) {
		return 0
	}
	return p.in[p.at]
}

func (p *parser) sum() (*big.Rat, error) {
	v, err := p.product()
	for err == nil {
		op := p.peek()
		if op != '+' && op != '-' {
			return v, nil
		}
		p.at++
		var r *big.Rat
		if r, err = p.product(); err == nil {
			if op == '+' {
				v = new(big.Rat).Add(v, r)
			} else {
				v = new(big.Rat).Sub(v, r)
			}
		}
	}
	return nil, err
}

func (p *parser) product() (*big.Rat, error) {
	v, err := p.sign()
	for err == nil {
		op := p.peek()
		if op != '*' && op != '/' && op != '%' {
			return v, nil
		}
		p.at++
		if next := p.peek(); op == '%' && !unicode.IsDigit(next) && next != '(' { // yüzde: 240 * 15%
			v = new(big.Rat).Quo(v, big.NewRat(100, 1))
			continue
		}
		var r *big.Rat
		if r, err = p.sign(); err != nil {
			break
		}
		if op != '*' && r.Sign() == 0 {
			return nil, errors.New("sıfıra bölünmez")
		}
		switch op {
		case '*':
			v = new(big.Rat).Mul(v, r)
		case '/':
			v = new(big.Rat).Quo(v, r)
		default:
			if !v.IsInt() || !r.IsInt() {
				return nil, errExpression
			}
			v = new(big.Rat).SetInt(new(big.Int).Rem(v.Num(), r.Num()))
		}
	}
	return nil, err
}

func (p *parser) sign() (*big.Rat, error) {
	if p.depth++; p.depth > 100 {
		return nil, errExpression
	}
	defer func() { p.depth-- }()
	switch p.peek() {
	case '-':
		p.at++
		v, err := p.sign()
		if err != nil {
			return nil, err
		}
		return new(big.Rat).Neg(v), nil
	case '+':
		p.at++
		return p.sign()
	}
	return p.power()
}

func (p *parser) power() (*big.Rat, error) {
	base, err := p.atom()
	if err != nil || p.peek() != '^' {
		return base, err
	}
	p.at++
	exp, err := p.sign()
	if err != nil {
		return nil, err
	}
	f, _ := exp.Float64()
	if !exp.IsInt() || math.Abs(f) > maxPower || base.Num().BitLen()+base.Denom().BitLen() > 4096 {
		b, _ := base.Float64()
		return fromFloat(math.Pow(b, f))
	}
	if base.Sign() == 0 && f < 0 {
		return nil, errors.New("sıfıra bölünmez")
	}
	n := big.NewInt(int64(math.Abs(f)))
	v := new(big.Rat).SetFrac(new(big.Int).Exp(base.Num(), n, nil), new(big.Int).Exp(base.Denom(), n, nil))
	if f < 0 {
		v.Inv(v)
	}
	return v, nil
}

func (p *parser) atom() (*big.Rat, error) {
	switch c := p.peek(); {
	case c == '(':
		p.at++
		v, err := p.sum()
		if err == nil && p.peek() != ')' {
			err = errExpression
		}
		p.at++
		return v, err
	case strings.HasPrefix(string(p.in[p.at:]), "sqrt("):
		p.at += 4
		v, err := p.atom()
		if err != nil {
			return nil, err
		}
		f, _ := v.Float64()
		return fromFloat(math.Sqrt(f))
	}
	start := p.at
	for p.at < len(p.in) && (unicode.IsDigit(p.in[p.at]) || p.in[p.at] == '.') {
		p.at++
	}
	v, ok := new(big.Rat).SetString(string(p.in[start:p.at]))
	if !ok {
		return nil, errExpression
	}
	return v, nil
}

func fromFloat(f float64) (*big.Rat, error) {
	v := new(big.Rat)
	if math.IsNaN(f) || math.IsInf(f, 0) || v.SetFloat64(f) == nil {
		return nil, errors.New("sonuç hesaplanamıyor")
	}
	return v, nil
}
