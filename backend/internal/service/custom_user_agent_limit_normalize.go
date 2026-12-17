package service

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxNormalizedUALabelBytes = 255
	maxStoredRawUABytes       = 512
	windows11MinBuild         = 22000
)

var (
	uaVersionTokenRegex       = regexp.MustCompile(`^[vV]?\d+(?:[._-]\d+)*(?:[-+][0-9A-Za-z._-]+)?$`)
	uaEnvWindows10BuildRegex  = regexp.MustCompile(`^10[._]0[._](\d+)(?:[._-].*)?$`)
	uaEnvCompoundVersionRegex = regexp.MustCompile(`^([vV]?)(\d+)(?:[._]\d+)+(?:[-+][0-9A-Za-z._-]+)?$`)
)

// NormalizeUserAgentForLimit normalizes a raw User-Agent header into a stable deduplication key
// and display label. It strips client, terminal, trailing build/originator versions, and OS
// minor/patch/build versions while preserving the client name and primary environment block
// (OS name, OS major version, architecture). Windows NT 10.0.<build> is mapped to Windows 11
// when build >= 22000 and Windows 10 otherwise.
func NormalizeUserAgentForLimit(raw string) (key string, label string) {
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if collapsed == "" {
		return "(empty)", "(empty)"
	}

	prefix := collapsed
	env := ""
	if openIdx := strings.IndexByte(collapsed, '('); openIdx >= 0 {
		prefix = strings.TrimSpace(collapsed[:openIdx])
		rest := collapsed[openIdx+1:]
		if closeIdx := strings.IndexByte(rest, ')'); closeIdx >= 0 {
			env = normalizeUAEnvSegment(rest[:closeIdx])
		} else {
			env = normalizeUAEnvSegment(rest)
		}
	}

	cleanPrefix := stripClientPrefixVersions(prefix)
	switch {
	case cleanPrefix != "" && env != "":
		label = cleanPrefix + " (" + env + ")"
	case cleanPrefix != "":
		label = cleanPrefix
	case env != "":
		label = "(" + env + ")"
	default:
		label = collapsed
	}

	label = truncateUTF8Bytes(label, maxNormalizedUALabelBytes)
	return strings.ToLower(label), label
}

// TruncateRawUserAgent trims whitespace and bounds raw User-Agent strings safely on UTF-8 boundaries.
func TruncateRawUserAgent(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return truncateUTF8Bytes(trimmed, maxStoredRawUABytes)
}

func normalizeUAEnvSegment(segment string) string {
	parts := strings.Split(segment, ";")
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		normalized := normalizeUAEnvPart(part)
		if normalized != "" {
			cleaned = append(cleaned, normalized)
		}
	}
	return strings.Join(cleaned, "; ")
}

func normalizeUAEnvPart(part string) string {
	tokens := strings.Fields(strings.TrimSpace(part))
	if len(tokens) == 0 {
		return ""
	}
	out := make([]string, 0, len(tokens))
	for i, tok := range tokens {
		trailingComma := ""
		core := tok
		if len(core) > 1 && strings.HasSuffix(core, ",") {
			trailingComma = ","
			core = core[:len(core)-1]
		}
		out = append(out, normalizeUAEnvToken(tokens, i, core)+trailingComma)
	}
	return strings.Join(out, " ")
}

func isWindowsVersionContext(tokens []string, idx int) bool {
	if idx >= 1 && strings.EqualFold(tokens[idx-1], "windows") {
		return true
	}
	if idx >= 2 && strings.EqualFold(tokens[idx-2], "windows") && strings.EqualFold(tokens[idx-1], "nt") {
		return true
	}
	return false
}

func normalizeWindowsBuildMajor(buildStr string) string {
	if build, err := strconv.Atoi(buildStr); err == nil && build >= windows11MinBuild {
		return "11"
	}
	return "10"
}

func normalizeUAEnvToken(tokens []string, idx int, core string) string {
	if isWindowsVersionContext(tokens, idx) {
		if m := uaEnvWindows10BuildRegex.FindStringSubmatch(core); len(m) == 2 {
			return normalizeWindowsBuildMajor(m[1])
		}
	}
	if m := uaEnvCompoundVersionRegex.FindStringSubmatch(core); len(m) == 3 {
		return m[1] + m[2]
	}
	if sepIdx := strings.IndexAny(core, "/:"); sepIdx > 0 && sepIdx < len(core)-1 {
		left := core[:sepIdx]
		sep := core[sepIdx : sepIdx+1]
		right := core[sepIdx+1:]
		if strings.EqualFold(left, "windows") {
			if m := uaEnvWindows10BuildRegex.FindStringSubmatch(right); len(m) == 2 {
				return left + sep + normalizeWindowsBuildMajor(m[1])
			}
		}
		if m := uaEnvCompoundVersionRegex.FindStringSubmatch(right); len(m) == 3 {
			return left + sep + m[1] + m[2]
		}
	}
	return core
}

func stripClientPrefixVersions(prefix string) string {
	fields := strings.Fields(prefix)
	if len(fields) == 0 {
		return ""
	}
	out := make([]string, 0, len(fields))
	for _, tok := range fields {
		if slashIdx := strings.IndexByte(tok, '/'); slashIdx > 0 && slashIdx < len(tok)-1 {
			name := tok[:slashIdx]
			ver := tok[slashIdx+1:]
			if isUAVersionToken(ver) {
				out = append(out, name)
				continue
			}
			out = append(out, tok)
			continue
		}
		if len(out) > 0 && isUAVersionToken(tok) {
			continue
		}
		out = append(out, tok)
	}
	if len(out) == 0 {
		return prefix
	}
	return strings.Join(out, " ")
}

func isUAVersionToken(tok string) bool {
	return uaVersionTokenRegex.MatchString(tok)
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && !utf8.RuneStart(s[maxBytes]) {
		maxBytes--
	}
	return s[:maxBytes]
}
