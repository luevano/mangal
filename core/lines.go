package core

import "github.com/luevano/mangal/v5/i18n"

// tx is the dictionary's message code with its args as name, value pairs (a plan's line).
func tx(code string, kv ...string) i18n.Msg {
	m := i18n.Msg{Code: code}
	if len(kv) != 0 {
		m.Args = make(map[string]string, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			m.Args[kv[i]] = kv[i+1]
		}
	}
	return m
}

// nestTx is m as the arg name of the message code (i18n.Nested), with more args: m itself
// must have no nested args.
func nestTx(code, name string, m i18n.Msg, kv ...string) i18n.Msg {
	out := tx(code, kv...)
	if out.Args == nil {
		out.Args = map[string]string{}
	}
	for k, v := range m.Args {
		out.Args[k] = v
	}
	out.Args[name+i18n.CodeSuffix] = m.Code
	return out
}
