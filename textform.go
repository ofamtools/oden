package oden

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Field is one key and value of an Object.
type Field struct {
	Key   string
	Value any
}

// Object is a JSON object that keeps its keys in order. WriteText reads
// every value as JSON values with objects as Object, so text lists the
// keys in the order the value's JSON has them; a command can also hand
// WriteText an Object it built (View.Text).
type Object []Field

// Get returns the value of key.
func (o Object) Get(key string) (any, bool) {
	for _, f := range o {
		if f.Key == key {
			return f.Value, true
		}
	}
	return nil, false
}

// MarshalJSON writes the object with its keys in order.
func (o Object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(f.Key)
		if err != nil {
			return nil, err
		}
		val, err := json.Marshal(f.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// WriteText writes v as readable text: a list of objects as a table
// (columns, or every key the rows have when columns is empty), one object
// as aligned "key  value" lines with nested objects as dotted keys and
// nested lists of objects as titled tables after them, a list of anything
// else one item per line, and a single value as itself. Nothing is left
// out: a cell that holds a nested value prints it as compact JSON, and a
// multi-line value keeps its lines, indented under its key.
func WriteText(w io.Writer, v any, columns []string) error {
	val, err := textValue(v)
	if err != nil {
		return err
	}
	var out strings.Builder
	switch x := val.(type) {
	case []any:
		if err := writeList(&out, x, columns); err != nil {
			return err
		}
	case Object:
		if err := writeObject(&out, x, columns); err != nil {
			return err
		}
	default:
		out.WriteString(scalarText(x) + "\n")
	}
	_, err = io.WriteString(w, out.String())
	return err
}

// textValue reads v through its JSON: nil, bool, json.Number, string,
// []any or Object.
func textValue(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return decodeOrdered(dec)
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := Object{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				val, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				obj = append(obj, Field{Key: keyTok.(string), Value: val})
			}
			_, err := dec.Token() // }
			return obj, err
		case '[':
			list := []any{}
			for dec.More() {
				val, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, val)
			}
			_, err := dec.Token() // ]
			return list, err
		}
		return nil, fmt.Errorf("oden: unexpected %v", t)
	}
	return tok, nil
}

// noneText is what an empty list or a missing value reads as on its own.
const noneText = "(none)"

func writeList(out *strings.Builder, list []any, columns []string) error {
	if len(list) == 0 {
		out.WriteString(noneText + "\n")
		return nil
	}
	if !allObjects(list) {
		for _, item := range list {
			out.WriteString(scalarText(item) + "\n")
		}
		return nil
	}
	return writeObjectTable(out, list, columns)
}

func allObjects(list []any) bool {
	for _, item := range list {
		if _, ok := item.(Object); !ok {
			return false
		}
	}
	return len(list) > 0
}

// writeObjectTable writes rows of objects through WriteTable.
func writeObjectTable(out *strings.Builder, list []any, columns []string) error {
	if len(columns) == 0 {
		seen := map[string]bool{}
		for _, item := range list {
			for _, f := range item.(Object) {
				if !seen[f.Key] {
					seen[f.Key] = true
					columns = append(columns, f.Key)
				}
			}
		}
	}
	rows := make([][]string, 0, len(list))
	for _, item := range list {
		row := make([]string, len(columns))
		for i, col := range columns {
			if v, ok := lookupPath(item.(Object), col); ok {
				row[i] = scalarText(v)
			}
		}
		rows = append(rows, row)
	}
	return WriteTable(out, columns, rows)
}

// lookupPath finds key in obj, or a dotted path into nested objects.
func lookupPath(obj Object, key string) (any, bool) {
	if v, ok := obj.Get(key); ok {
		return v, true
	}
	head, rest, ok := strings.Cut(key, ".")
	if !ok {
		return nil, false
	}
	inner, ok := obj.Get(head)
	if !ok {
		return nil, false
	}
	nested, ok := inner.(Object)
	if !ok {
		return nil, false
	}
	return lookupPath(nested, rest)
}

// textLine is one "key  value" line of an object.
type textLine struct{ key, value string }

// textSection is a nested list of objects, written as a titled table.
type textSection struct {
	key  string
	list []any
}

func writeObject(out *strings.Builder, obj Object, columns []string) error {
	var lines []textLine
	var sections []textSection
	collectObject(obj, "", &lines, &sections)
	writeLines(out, lines)
	for _, s := range sections {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		fmt.Fprintf(out, "%s (%d)\n", s.key, len(s.list))
		if err := writeObjectTable(out, s.list, columns); err != nil {
			return err
		}
	}
	if len(lines) == 0 && len(sections) == 0 {
		out.WriteString(noneText + "\n")
	}
	return nil
}

func collectObject(obj Object, prefix string, lines *[]textLine, sections *[]textSection) {
	for _, f := range obj {
		key := prefix + f.Key
		switch v := f.Value.(type) {
		case Object:
			if len(v) == 0 {
				*lines = append(*lines, textLine{key, ""})
				continue
			}
			collectObject(v, key+".", lines, sections)
		case []any:
			if allObjects(v) {
				*sections = append(*sections, textSection{key, v})
				continue
			}
			*lines = append(*lines, textLine{key, scalarText(v)})
		default:
			*lines = append(*lines, textLine{key, scalarText(v)})
		}
	}
}

// writeLines writes aligned "key  value" lines; a value's later lines are
// indented under its first.
func writeLines(out *strings.Builder, lines []textLine) {
	width := 0
	for _, l := range lines {
		width = max(width, len(l.key))
	}
	pad := strings.Repeat(" ", width+2)
	for _, l := range lines {
		parts := strings.Split(strings.ReplaceAll(l.value, "\r\n", "\n"), "\n")
		out.WriteString(strings.TrimRight(l.key+pad[len(l.key):]+parts[0], " ") + "\n")
		for _, part := range parts[1:] {
			out.WriteString(strings.TrimRight(pad+part, " ") + "\n")
		}
	}
}

// scalarText is a value as one piece of text: a string as itself, a
// number or bool as written, null as nothing, a list of plain values joined
// by ", ", anything nested as compact JSON.
func scalarText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			switch item.(type) {
			case Object, []any:
				return compactJSON(v)
			}
			parts = append(parts, scalarText(item))
		}
		return strings.Join(parts, ", ")
	}
	return compactJSON(v)
}

func compactJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
