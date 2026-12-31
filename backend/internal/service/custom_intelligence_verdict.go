package service

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	IntelligenceTestRetentionHours        = 72
	IntelligenceTestMaxRetainedPerAccount = 250

	IntelligenceTestProbeDingdong = "dingdong"
	IntelligenceTestProbePelican  = "pelican"
	IntelligenceTestProbeCustom   = "custom"

	IntelligenceTestTriggerManual = "manual"
	IntelligenceTestTriggerAuto   = "auto"

	IntelligenceTestVerdictPass    = "pass"
	IntelligenceTestVerdictFail    = "fail"
	IntelligenceTestVerdictUnknown = "unknown"

	DefaultDingdongPrompt            = "叮咚鸡"
	DefaultIntelligenceScheduleModel = "gpt-6.3-astra"
	DefaultIntelligenceScheduleEff   = "xhigh"

	intelligenceOutputPreviewMaxRunes = 140
)

var (
	defaultDingdongKeywords = []string{
		"大狗叫",
		"大狗大狗叫",
		"大狗大狗叫叫",
		"大狗大狗叫叫叫",
	}

	svgOpenTagPattern   = regexp.MustCompile(`(?i)<svg\b`)
	svgPrimitivePattern = regexp.MustCompile(`(?i)<(?:path|circle|ellipse|rect|polygon|polyline|line)\b`)
	svgAnimationPattern = regexp.MustCompile(`(?i)<animate(?:Transform|Motion)?\b|@keyframes\b|\brequestAnimationFrame\b`)
	svgGradientPattern  = regexp.MustCompile(`(?i)<(?:linear|radial)Gradient\b`)
)

// DefaultDingdongKeywordsSlice returns a fresh copy of the default pass keywords.
func DefaultDingdongKeywordsSlice() []string {
	out := make([]string, len(defaultDingdongKeywords))
	copy(out, defaultDingdongKeywords)
	return out
}

// DetectIntelligenceProbeType validates an explicit probe type or infers it from the prompt.
func DetectIntelligenceProbeType(explicitType, prompt string) string {
	switch strings.ToLower(strings.TrimSpace(explicitType)) {
	case IntelligenceTestProbeDingdong:
		return IntelligenceTestProbeDingdong
	case IntelligenceTestProbePelican:
		return IntelligenceTestProbePelican
	case IntelligenceTestProbeCustom:
		return IntelligenceTestProbeCustom
	}
	trimmed := strings.TrimSpace(prompt)
	if strings.Contains(trimmed, "叮咚鸡") {
		return IntelligenceTestProbeDingdong
	}
	if strings.Contains(trimmed, "鹈鹕") || strings.Contains(strings.ToLower(trimmed), "pelican") {
		return IntelligenceTestProbePelican
	}
	return IntelligenceTestProbeCustom
}

func normalizeDingdongMatchText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			_, _ = b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// EvaluateDingdongVerdict matches the reply against configured keywords (longest first, case-insensitive,
// ignoring punctuation, whitespace, and symbols).
func EvaluateDingdongVerdict(output, finalMessage string, keywords []string) (verdict, reason string) {
	text := strings.TrimSpace(output)
	if text == "" {
		text = strings.TrimSpace(finalMessage)
	}
	if text == "" {
		return IntelligenceTestVerdictFail, "模型未返回内容"
	}
	candidates := keywords
	if len(candidates) == 0 {
		candidates = defaultDingdongKeywords
	}
	cleaned := make([]string, 0, len(candidates))
	for _, kw := range candidates {
		trimmed := strings.TrimSpace(kw)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		cleaned = DefaultDingdongKeywordsSlice()
	}
	sort.SliceStable(cleaned, func(i, j int) bool {
		return utf8.RuneCountInString(cleaned[i]) > utf8.RuneCountInString(cleaned[j])
	})
	lowerText := strings.ToLower(text)
	normText := normalizeDingdongMatchText(text)
	for _, kw := range cleaned {
		if strings.Contains(lowerText, strings.ToLower(kw)) {
			return IntelligenceTestVerdictPass, fmt.Sprintf("命中关键词「%s」", kw)
		}
		if normKW := normalizeDingdongMatchText(kw); normKW != "" && strings.Contains(normText, normKW) {
			return IntelligenceTestVerdictPass, fmt.Sprintf("命中关键词「%s」", kw)
		}
	}
	return IntelligenceTestVerdictFail, "未命中口令关键词"
}

// EvaluatePelicanSVG inspects SVG presence, vector primitive count, animation hints, and gradients
// to provide a structural reference verdict that administrators can manually override.
func EvaluatePelicanSVG(output string) (verdict, reason string, nodeCount int) {
	if !svgOpenTagPattern.MatchString(output) {
		return IntelligenceTestVerdictFail, "未检测到 SVG 图形", 0
	}
	nodeCount = len(svgPrimitivePattern.FindAllStringIndex(output, -1))
	hasAnim := svgAnimationPattern.MatchString(output)
	hasGradient := svgGradientPattern.MatchString(output)
	if (nodeCount >= 40 && hasAnim) || nodeCount >= 55 {
		detail := "含动态/丰富细节"
		if !hasAnim && hasGradient {
			detail = "含渐变与丰富细节"
		}
		return IntelligenceTestVerdictPass, fmt.Sprintf("结构参考：检测到 %d 个图形节点（%s），可由管理员人工复核", nodeCount, detail), nodeCount
	}
	return IntelligenceTestVerdictFail, fmt.Sprintf("结构参考：仅检测到 %d 个基础图形节点（缺少动画或细节偏简陋），建议管理员复核", nodeCount), nodeCount
}

// BuildIntelligenceOutputPreview returns a concise, UTF-8 safe single-line summary for list tooltips.
func BuildIntelligenceOutputPreview(probeType, output, finalMessage string, nodeCount int) string {
	if probeType == IntelligenceTestProbePelican {
		if nodeCount > 0 {
			return fmt.Sprintf("SVG 作品（%d 节点）", nodeCount)
		}
		if svgOpenTagPattern.MatchString(output) {
			return "SVG 作品"
		}
		return "未检测到 SVG"
	}
	text := strings.TrimSpace(output)
	if text == "" {
		text = strings.TrimSpace(finalMessage)
	}
	if text == "" {
		return ""
	}
	collapsed := strings.Join(strings.Fields(text), " ")
	runes := []rune(collapsed)
	if len(runes) > intelligenceOutputPreviewMaxRunes {
		return string(runes[:intelligenceOutputPreviewMaxRunes-1]) + "…"
	}
	return collapsed
}

// EvaluateIntelligenceRecord computes and populates verdict fields and preview metadata on a terminal record.
func EvaluateIntelligenceRecord(record *IntelligenceTest, keywords []string) {
	if record == nil {
		return
	}
	record.ProbeType = DetectIntelligenceProbeType(record.ProbeType, record.Prompt)
	if record.Status == "failed" {
		record.Verdict = IntelligenceTestVerdictFail
		record.AutoVerdict = IntelligenceTestVerdictFail
		if strings.TrimSpace(record.VerdictReason) == "" {
			record.VerdictReason = "测试执行失败"
		}
		record.OutputPreview = ""
		record.SVGNodeCount = 0
		return
	}
	if record.Status != "succeeded" {
		return
	}
	switch record.ProbeType {
	case IntelligenceTestProbeDingdong:
		v, r := EvaluateDingdongVerdict(record.Output, record.FinalMessage, keywords)
		record.Verdict = v
		record.AutoVerdict = v
		record.VerdictReason = r
		record.SVGNodeCount = 0
		record.OutputPreview = BuildIntelligenceOutputPreview(record.ProbeType, record.Output, record.FinalMessage, 0)
	case IntelligenceTestProbePelican:
		v, r, count := EvaluatePelicanSVG(record.Output)
		record.Verdict = v
		record.AutoVerdict = v
		record.VerdictReason = r
		record.SVGNodeCount = count
		record.OutputPreview = BuildIntelligenceOutputPreview(record.ProbeType, record.Output, record.FinalMessage, count)
	default:
		text := strings.TrimSpace(record.Output)
		if text == "" {
			text = strings.TrimSpace(record.FinalMessage)
		}
		if text != "" {
			record.Verdict = IntelligenceTestVerdictPass
			record.AutoVerdict = IntelligenceTestVerdictPass
			record.VerdictReason = "自定义测试已完成"
		} else {
			record.Verdict = IntelligenceTestVerdictFail
			record.AutoVerdict = IntelligenceTestVerdictFail
			record.VerdictReason = "模型未返回内容"
		}
		record.SVGNodeCount = 0
		record.OutputPreview = BuildIntelligenceOutputPreview(record.ProbeType, record.Output, record.FinalMessage, 0)
	}
}

func cryptoRandUnit() float64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0.5
	}
	// Use top 53 bits for uniform [0, 1) float64.
	v := binary.BigEndian.Uint64(b[:]) >> 11
	return float64(v) / float64(uint64(1)<<53)
}

// ComputeNextScheduledRun advances non-zero prevScheduled forward by at least one interval
// (preventing early negative-jitter runs from re-triggering the same slot), then skips any
// missed downtime intervals without burst catch-up, and applies uniform random jitter in [-jitterMinutes, +jitterMinutes].
func ComputeNextScheduledRun(prevScheduled, now time.Time, interval time.Duration, jitterMinutes int, randUnit func() float64) (nextScheduled, nextRun time.Time) {
	now = now.UTC()
	if interval <= 0 {
		interval = 30 * time.Minute
	}
	if jitterMinutes < 0 {
		jitterMinutes = 0
	}
	if randUnit == nil {
		randUnit = cryptoRandUnit
	}
	if prevScheduled.IsZero() {
		nextScheduled = now.Add(interval)
	} else {
		nextScheduled = prevScheduled.UTC().Add(interval)
		for !nextScheduled.After(now) {
			nextScheduled = nextScheduled.Add(interval)
		}
	}
	var jitter time.Duration
	if jitterMinutes > 0 {
		u := randUnit()
		if u < 0 {
			u = 0
		} else if u > 1 {
			u = 1
		}
		jitter = time.Duration((u*2 - 1) * float64(jitterMinutes) * float64(time.Minute))
		maxShift := interval / 2
		if jitter > maxShift {
			jitter = maxShift
		} else if jitter < -maxShift {
			jitter = -maxShift
		}
	}
	nextRun = nextScheduled.Add(jitter)
	minRun := now.Add(15 * time.Second)
	if nextRun.Before(minRun) {
		nextRun = minRun
	}
	return nextScheduled, nextRun
}
