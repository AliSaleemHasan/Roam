package agent

import "strings"

const (
	maxIncompleteCSILen = 64
	maxIncompleteOSCLen = 256
)

func stripANSIStreaming(input string) (string, string) {
	var b strings.Builder
	b.Grow(len(input))

	for i := 0; i < len(input); {
		ch := input[i]
		if ch == 0x1b {
			if i+1 >= len(input) {
				return b.String(), input[i:]
			}
			switch input[i+1] {
			case '[':
				next, incomplete := consumeCSI(input, i)
				if incomplete {
					return b.String(), input[i:]
				}
				i = next
				continue
			case ']':
				next, incomplete := consumeOSC(input, i)
				if incomplete {
					return b.String(), input[i:]
				}
				i = next
				continue
			default:
				i += 2
				continue
			}
		}

		if ch == '\r' || ch == 0x7f || (ch < 0x20 && ch != '\n' && ch != '\t') {
			i++
			continue
		}

		b.WriteByte(ch)
		i++
	}

	return b.String(), ""
}

func consumeCSI(input string, start int) (int, bool) {
	end := start + 2
	for end < len(input) && (input[end] < 0x40 || input[end] > 0x7e) {
		end++
	}
	if end >= len(input) {
		if len(input)-start < maxIncompleteCSILen {
			return start, true
		}
		return start + 2, false
	}
	return end + 1, false
}

func consumeOSC(input string, start int) (int, bool) {
	for end := start + 2; end < len(input); end++ {
		if input[end] == 0x07 {
			return end + 1, false
		}
		if input[end] == 0x1b && end+1 < len(input) && input[end+1] == '\\' {
			return end + 2, false
		}
	}
	if len(input)-start < maxIncompleteOSCLen {
		return start, true
	}
	return start + 2, false
}
