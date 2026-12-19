package library

import "github.com/luevano/mangal/v5/i18n"

// msg is the dictionary's message code with its args as name, value pairs.
func msg(code string, kv ...string) i18n.Msg {
	m := i18n.Msg{Code: code}
	if len(kv) != 0 {
		m.Args = make(map[string]string, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			m.Args[kv[i]] = kv[i+1]
		}
	}
	return m
}

// nest is m as the arg name of the message code (an arg x_code, i18n.Nested), with more
// args: m itself must have no nested args.
func nest(code, name string, m i18n.Msg, kv ...string) i18n.Msg {
	out := msg(code, kv...)
	if out.Args == nil {
		out.Args = map[string]string{}
	}
	for k, v := range m.Args {
		out.Args[k] = v
	}
	out.Args[name+i18n.CodeSuffix] = m.Code
	return out
}

// Indent is m indented as a plan's sub-line.
func Indent(m i18n.Msg) i18n.Msg { return nest("plan.line.indent", "line", m) }
