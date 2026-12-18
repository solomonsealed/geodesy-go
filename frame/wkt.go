package frame

import (
	"fmt"
	"strconv"
	"strings"
)

// node is one WKT element: KEY[child, child, ...]. A child is a quoted string,
// a bare word or number, or another node.
type node struct {
	key      string
	values   []string // strings and numbers, in order, as written
	children []*node
}

// child returns the first child with one of the keys.
func (n *node) child(keys ...string) *node {
	for _, c := range n.children {
		for _, k := range keys {
			if strings.EqualFold(c.key, k) {
				return c
			}
		}
	}
	return nil
}

// find returns the first node, depth first, with one of the keys.
func (n *node) find(keys ...string) *node {
	for _, k := range keys {
		if strings.EqualFold(n.key, k) {
			return n
		}
	}
	for _, c := range n.children {
		if f := c.find(keys...); f != nil {
			return f
		}
	}
	return nil
}

func (n *node) name() string {
	if n == nil || len(n.values) == 0 {
		return ""
	}
	return n.values[0]
}

// code returns the EPSG code in an AUTHORITY or ID child, or 0.
func (n *node) code() int {
	if n == nil {
		return 0
	}
	for _, c := range n.children {
		if (strings.EqualFold(c.key, "AUTHORITY") || strings.EqualFold(c.key, "ID")) && len(c.values) >= 2 &&
			strings.EqualFold(c.values[0], "EPSG") {
			v, _ := strconv.Atoi(c.values[1])
			return v
		}
	}
	return 0
}

// unitFactor returns the metres per unit of a UNIT or LENGTHUNIT child, or 0.
func (n *node) unitFactor() float64 {
	if n == nil {
		return 0
	}
	u := n.child("LENGTHUNIT", "UNIT")
	if u == nil {
		// WKT2 puts units on the coordinate system or on each axis.
		if cs := n.child("CS"); cs != nil {
			u = cs.child("LENGTHUNIT", "UNIT")
		}
		if u == nil {
			if ax := n.child("AXIS"); ax != nil {
				u = ax.child("LENGTHUNIT", "UNIT")
			}
		}
	}
	if u == nil || len(u.values) < 2 {
		return 0
	}
	f, err := strconv.ParseFloat(u.values[1], 64)
	if err != nil {
		return 0
	}
	return f
}

type wktParser struct {
	s   string
	pos int
}

func (p *wktParser) skip() {
	for p.pos < len(p.s) && strings.ContainsRune(" \t\r\n", rune(p.s[p.pos])) {
		p.pos++
	}
}

func parseWKT(s string) (*node, error) {
	p := &wktParser{s: strings.TrimRight(s, "\x00")}
	p.skip()
	n, err := p.node()
	if err != nil {
		return nil, err
	}
	return n, nil
}

func (p *wktParser) node() (*node, error) {
	start := p.pos
	for p.pos < len(p.s) && (isWord(p.s[p.pos])) {
		p.pos++
	}
	n := &node{key: p.s[start:p.pos]}
	p.skip()
	if p.pos >= len(p.s) || (p.s[p.pos] != '[' && p.s[p.pos] != '(') {
		return nil, fmt.Errorf("frame: WKT: expected [ after %q at %d", n.key, p.pos)
	}
	closer := byte(']')
	if p.s[p.pos] == '(' {
		closer = ')'
	}
	p.pos++
	for {
		p.skip()
		if p.pos >= len(p.s) {
			return nil, fmt.Errorf("frame: WKT: unterminated %s", n.key)
		}
		switch c := p.s[p.pos]; {
		case c == closer:
			p.pos++
			return n, nil
		case c == ',':
			p.pos++
		case c == '"':
			p.pos++
			var b strings.Builder
			for p.pos < len(p.s) {
				if p.s[p.pos] == '"' {
					if p.pos+1 < len(p.s) && p.s[p.pos+1] == '"' { // "" escapes a quote
						b.WriteByte('"')
						p.pos += 2
						continue
					}
					break
				}
				b.WriteByte(p.s[p.pos])
				p.pos++
			}
			p.pos++
			n.values = append(n.values, b.String())
		default:
			start := p.pos
			for p.pos < len(p.s) && isWord(p.s[p.pos]) {
				p.pos++
			}
			word := p.s[start:p.pos]
			p.skip()
			if p.pos < len(p.s) && (p.s[p.pos] == '[' || p.s[p.pos] == '(') {
				p.pos = start
				child, err := p.node()
				if err != nil {
					return nil, err
				}
				n.children = append(n.children, child)
				continue
			}
			if word == "" {
				return nil, fmt.Errorf("frame: WKT: unexpected %q at %d", p.s[p.pos], p.pos)
			}
			n.values = append(n.values, word)
		}
	}
}

func isWord(c byte) bool {
	return c == '_' || c == '.' || c == '-' || c == '+' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
