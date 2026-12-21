package aptmirror

import (
	"fmt"
	"strings"
)

const ubuntuArchiveKeyring = "/usr/share/keyrings/ubuntu-archive-keyring.gpg"

type fieldSpan struct {
	text       string
	start, end int
}

func transform(path string, content []byte, target, codename string) ([]byte, []string, int, error) {
	lines := strings.SplitAfter(string(content), "\n")
	if strings.HasSuffix(path, ".sources") {
		return transformDeb822(lines, target, codename)
	}
	return transformSourcesList(lines, target, codename)
}

func splitLine(raw string) (body, ending string) {
	body = raw
	if strings.HasSuffix(body, "\n") {
		body = strings.TrimSuffix(body, "\n")
		ending = "\n"
	}
	if strings.HasSuffix(body, "\r") {
		body = strings.TrimSuffix(body, "\r")
		ending = "\r" + ending
	}
	return body, ending
}

func joinLine(body, ending string) string {
	return body + ending
}

func setDeb822Value(raw, value string) string {
	body, ending := splitLine(raw)
	colon := strings.Index(body, ":")
	valueStart := colon + 1
	for valueStart < len(body) && (body[valueStart] == ' ' || body[valueStart] == '\t') {
		valueStart++
	}
	return joinLine(body[:valueStart]+value, ending)
}

func signedByFromOptions(optionsText string) string {
	optionsText = strings.TrimPrefix(optionsText, "[")
	optionsText = strings.TrimSuffix(optionsText, "]")
	for _, option := range strings.Fields(optionsText) {
		if strings.HasPrefix(option, "signed-by=") {
			return strings.TrimPrefix(option, "signed-by=")
		}
	}
	return ""
}

func fieldsWithSpans(body string) []fieldSpan {
	fields := make([]fieldSpan, 0)
	for i := 0; i < len(body); {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t') {
			i++
		}
		if i == len(body) {
			break
		}
		start := i
		for i < len(body) && body[i] != ' ' && body[i] != '\t' {
			i++
		}
		fields = append(fields, fieldSpan{text: body[start:i], start: start, end: i})
	}
	return fields
}

func transformSourcesList(lines []string, target, codename string) ([]byte, []string, int, error) {
	result := make([]string, len(lines))
	currentURIs := make([]string, 0)
	managed := 0

	for i, raw := range lines {
		body, ending := splitLine(raw)
		trimmed := strings.TrimSpace(body)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			result[i] = raw
			continue
		}

		fields := fieldsWithSpans(body)
		if len(fields) == 0 || (fields[0].text != "deb" && fields[0].text != "deb-src") {
			result[i] = raw
			continue
		}

		uriIndex := 1
		signedBy := ""
		optionsEnd := -1
		if len(fields) > 1 && strings.HasPrefix(fields[1].text, "[") {
			foundEnd := false
			for index := 1; index < len(fields); index++ {
				if strings.Contains(fields[index].text, "]") {
					optionsText := body[fields[1].start:fields[index].end]
					signedBy = signedByFromOptions(optionsText)
					optionsEnd = fields[index].end
					uriIndex = index + 1
					foundEnd = true
					break
				}
			}
			if !foundEnd {
				return nil, nil, 0, fmt.Errorf("line %d has an unterminated deb options block", i+1)
			}
		}
		if uriIndex+1 >= len(fields) {
			return nil, nil, 0, fmt.Errorf("line %d does not contain both URI and suite", i+1)
		}

		suite := fields[uriIndex+1].text
		if !ubuntuSuite(suite, codename) {
			result[i] = raw
			continue
		}

		uri := fields[uriIndex].text
		components := make([]string, 0)
		for index := uriIndex + 2; index < len(fields); index++ {
			if strings.HasPrefix(fields[index].text, "#") {
				break
			}
			components = append(components, fields[index].text)
		}
		if !trustedUbuntuSource(uri, signedBy, components) {
			result[i] = raw
			continue
		}

		managed++
		currentURIs = append(currentURIs, redactURI(uri))
		if uri == target {
			result[i] = raw
			continue
		}

		span := fields[uriIndex]
		changed := body[:span.start] + target + body[span.end:]
		if signedBy == "" {
			// An official host is trusted only while it remains official. Pin
			// the Ubuntu key when moving it to a custom mirror so later plans
			// can still recognize the entry without trusting lookalike URLs.
			if optionsEnd >= 0 {
				insertAt := optionsEnd - 1
				separator := " "
				if strings.TrimSpace(body[fields[1].start:insertAt]) == "[" {
					separator = ""
				}
				option := "signed-by=" + ubuntuArchiveKeyring
				changed = changed[:insertAt] + separator + option + changed[insertAt:]
			} else {
				insertAt := span.start
				option := "[signed-by=" + ubuntuArchiveKeyring + "] "
				changed = changed[:insertAt] + option + changed[insertAt:]
			}
		}
		result[i] = joinLine(changed, ending)
	}

	return []byte(strings.Join(result, "")), unique(currentURIs), managed, nil
}

func transformDeb822(lines []string, target, codename string) ([]byte, []string, int, error) {
	result := append([]string(nil), lines...)
	currentURIs := make([]string, 0)
	managed := 0

	processBlock := func(start, end int) error {
		suites := make([]string, 0)
		components := make([]string, 0)
		signedBy := ""
		signedByLine := -1
		componentsLine := -1
		enabled := true
		uriLine := -1
		uriValue := ""
		hasContinuation := false

		for i := start; i < end; i++ {
			body, _ := splitLine(lines[i])
			if body == "" {
				continue
			}
			if strings.HasPrefix(body, " ") || strings.HasPrefix(body, "\t") {
				hasContinuation = true
				continue
			}

			key, value, found := strings.Cut(body, ":")
			if !found {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "suites":
				suites = strings.Fields(value)
			case "components":
				components = strings.Fields(value)
				componentsLine = i
			case "signed-by":
				signedBy = strings.TrimSpace(value)
				signedByLine = i
			case "enabled":
				switch strings.ToLower(strings.TrimSpace(value)) {
				case "yes", "true":
					enabled = true
				case "no", "false":
					enabled = false
				default:
					return fmt.Errorf("line %d has invalid Enabled value %q", i+1, value)
				}
			case "uris":
				if uriLine != -1 {
					return fmt.Errorf("line %d has multiple URIs fields in one stanza", i+1)
				}
				uriLine = i
				uriValue = strings.TrimSpace(value)
			}
		}

		if !enabled {
			return nil
		}

		matchesSuite := false
		for _, suite := range suites {
			if ubuntuSuite(suite, codename) {
				matchesSuite = true
				break
			}
		}
		if !matchesSuite {
			return nil
		}
		if hasContinuation {
			return fmt.Errorf("Ubuntu stanza around line %d uses folded fields, which this version does not rewrite", start+1)
		}
		if uriLine == -1 || uriValue == "" {
			return fmt.Errorf("Ubuntu stanza around line %d has no URIs field", start+1)
		}

		uris := strings.Fields(uriValue)
		recognized := 0
		for _, uri := range uris {
			if !trustedUbuntuSource(uri, signedBy, components) {
				continue
			}
			recognized++
			currentURIs = append(currentURIs, redactURI(uri))
		}
		if recognized == 0 {
			return nil
		}
		if recognized != len(uris) {
			return fmt.Errorf("Ubuntu stanza around line %d contains a mixture of trusted and untrusted URIs; refusing to rewrite it blindly", start+1)
		}

		managed++
		result[uriLine] = setDeb822Value(lines[uriLine], target)
		if signedBy == "" && uriValue != target {
			// Preserve trust after moving an official stanza to a custom host.
			if signedByLine >= 0 {
				result[signedByLine] = setDeb822Value(lines[signedByLine], ubuntuArchiveKeyring)
			} else {
				body, ending := splitLine(lines[componentsLine])
				lineBreak := ending
				if lineBreak == "" {
					lineBreak = "\n"
				}
				result[componentsLine] = body + lineBreak +
					"Signed-By: " + ubuntuArchiveKeyring + ending
			}
		}
		return nil
	}

	blockStart := 0
	for i, raw := range lines {
		body, _ := splitLine(raw)
		if strings.TrimSpace(body) != "" {
			continue
		}
		if err := processBlock(blockStart, i); err != nil {
			return nil, nil, 0, err
		}
		blockStart = i + 1
	}
	if blockStart < len(lines) {
		if err := processBlock(blockStart, len(lines)); err != nil {
			return nil, nil, 0, err
		}
	}

	return []byte(strings.Join(result, "")), unique(currentURIs), managed, nil
}
