package tool

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// 只允许十进制数和四则运算。限制输入长度，避免过深的表达式占用过多资源。
var arithmetic = regexp.MustCompile(`^[0-9.()+*/ \t-]+$`)

func calculate(expr string) (float64, error) {
	if len(expr) > 512 || !arithmetic.MatchString(expr) || strings.Contains(expr, "//") || strings.Contains(expr, "/*") {
		return 0, errors.New("expected arithmetic expression of up to 512 bytes")
	}
	tree, err := parser.ParseExpr(expr)
	if err != nil {
		return 0, errors.New("invalid expression")
	}
	return evaluate(tree)
}

func evaluate(node ast.Expr) (float64, error) {
	switch n := node.(type) {
	case *ast.BasicLit:
		return strconv.ParseFloat(n.Value, 64)
	case *ast.ParenExpr:
		return evaluate(n.X)
	case *ast.UnaryExpr:
		v, err := evaluate(n.X)
		switch n.Op {
		case token.SUB:
			return -v, err
		case token.ADD:
			return v, err
		}
	case *ast.BinaryExpr:
		a, err := evaluate(n.X)
		if err != nil {
			return 0, err
		}
		b, err := evaluate(n.Y)
		if err != nil {
			return 0, err
		}
		var result float64
		switch n.Op {
		case token.ADD:
			result = a + b
		case token.SUB:
			result = a - b
		case token.MUL:
			result = a * b
		case token.QUO:
			if b == 0 {
				return 0, errors.New("division by zero")
			}
			result = a / b
		default:
			return 0, errors.New("unsupported operator")
		}
		if math.IsInf(result, 0) || math.IsNaN(result) {
			return 0, errors.New("numeric overflow")
		}
		return result, nil
	}
	return 0, errors.New("unsupported expression")
}
