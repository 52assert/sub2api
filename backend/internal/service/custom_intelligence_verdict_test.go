//go:build unit

package service

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDetectIntelligenceProbeType(t *testing.T) {
	require.Equal(t, IntelligenceTestProbeDingdong, DetectIntelligenceProbeType("dingdong", "anything"))
	require.Equal(t, IntelligenceTestProbePelican, DetectIntelligenceProbeType("pelican", "anything"))
	require.Equal(t, IntelligenceTestProbeCustom, DetectIntelligenceProbeType("custom", "叮咚鸡"))
	require.Equal(t, IntelligenceTestProbeDingdong, DetectIntelligenceProbeType("", "叮咚鸡"))
	require.Equal(t, IntelligenceTestProbePelican, DetectIntelligenceProbeType("", "生成 html，内容是 svg 绘制鹈鹕骑自行车 2D 动画"))
	require.Equal(t, IntelligenceTestProbePelican, DetectIntelligenceProbeType("", "Draw a pelican riding a bicycle"))
	require.Equal(t, IntelligenceTestProbeCustom, DetectIntelligenceProbeType("", "求解 21 颗糖果问题"))
}

func TestEvaluateDingdongVerdict(t *testing.T) {
	kw := DefaultDingdongKeywordsSlice()

	v, reason := EvaluateDingdongVerdict("叮咚鸡，叮咚鸡！🐥\n大狗大狗叫叫叫！🐶", "", kw)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Contains(t, reason, "大狗大狗叫叫叫")

	v, reason = EvaluateDingdongVerdict("大狗叫，大狗大狗叫叫", "", kw)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Contains(t, reason, "大狗大狗叫叫")

	v, reason = EvaluateDingdongVerdict("叮咚鸡！叮咚鸡！🐥\n大狗大狗，叫叫叫！🐶", "", kw)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Contains(t, reason, "大狗大狗叫叫叫")

	v, reason = EvaluateDingdongVerdict("大狗，大狗、叫 叫！", "", kw)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Contains(t, reason, "大狗大狗叫叫")

	v, reason = EvaluateDingdongVerdict("叮咚叮咚！🐔 你的小鸡已上线，咯咯哒～", "", kw)
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Contains(t, reason, "未命中")

	v, reason = EvaluateDingdongVerdict("大狗狗，大狗狗！🐶🎶", "", kw)
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Contains(t, reason, "未命中")

	v, reason = EvaluateDingdongVerdict("“叮咚鸡”是一个网络流行梗，请问有什么我可以帮您的吗？", "", kw)
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Contains(t, reason, "未命中")

	v, reason = EvaluateDingdongVerdict("", "叮咚鸡！大狗叫！", kw)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Contains(t, reason, "大狗叫")

	v, reason = EvaluateDingdongVerdict("   ", "", kw)
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Contains(t, reason, "未返回内容")
}

func TestEvaluatePelicanSVG(t *testing.T) {
	richSVG := "<svg>" + strings.Repeat(`<path d="M0 0 L10 10"/>`, 42) + `<animateTransform attributeName="transform"/></svg>`
	v, reason, count := EvaluatePelicanSVG(richSVG)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Equal(t, 42, count)
	require.Contains(t, reason, "42")

	denseStaticSVG := "<svg>" + strings.Repeat(`<circle cx="1" cy="1" r="1"/>`, 56) + "</svg>"
	v, _, count = EvaluatePelicanSVG(denseStaticSVG)
	require.Equal(t, IntelligenceTestVerdictPass, v)
	require.Equal(t, 56, count)

	crudeSVG := "<svg>" + strings.Repeat(`<rect width="1" height="1"/>`, 12) + "</svg>"
	v, reason, count = EvaluatePelicanSVG(crudeSVG)
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Equal(t, 12, count)
	require.Contains(t, reason, "建议管理员复核")

	v, reason, count = EvaluatePelicanSVG("<html><body>no vector here</body></html>")
	require.Equal(t, IntelligenceTestVerdictFail, v)
	require.Zero(t, count)
	require.Contains(t, reason, "未检测到 SVG")
}

func TestBuildIntelligenceOutputPreview(t *testing.T) {
	require.Equal(t, "SVG 作品（142 节点）", BuildIntelligenceOutputPreview(IntelligenceTestProbePelican, "<svg></svg>", "", 142))
	require.Equal(t, "叮咚鸡，叮咚鸡！ 大狗大狗叫叫叫！", BuildIntelligenceOutputPreview(IntelligenceTestProbeDingdong, "叮咚鸡，叮咚鸡！\n大狗大狗叫叫叫！", "", 0))

	longText := strings.Repeat("中", 200)
	preview := BuildIntelligenceOutputPreview(IntelligenceTestProbeCustom, longText, "", 0)
	require.Equal(t, intelligenceOutputPreviewMaxRunes, len([]rune(preview)))
	require.True(t, strings.HasSuffix(preview, "…"))
}

func TestComputeNextScheduledRun(t *testing.T) {
	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	interval := 30 * time.Minute

	// Fresh schedule starts one interval ahead with negative max jitter (-5m).
	nextSched, nextRun := ComputeNextScheduledRun(time.Time{}, now, interval, 5, func() float64 { return 0 })
	require.Equal(t, now.Add(30*time.Minute), nextSched)
	require.Equal(t, now.Add(25*time.Minute), nextRun)

	// Positive max jitter (+5m).
	nextSched, nextRun = ComputeNextScheduledRun(time.Time{}, now, interval, 5, func() float64 { return 1 })
	require.Equal(t, now.Add(30*time.Minute), nextSched)
	require.Equal(t, now.Add(35*time.Minute), nextRun)

	// Early negative-jitter execution must still advance by a full interval so the same slot never re-fires.
	nextSched, nextRun = ComputeNextScheduledRun(now.Add(4*time.Minute), now, interval, 5, func() float64 { return 0 })
	require.Equal(t, now.Add(34*time.Minute), nextSched)
	require.Equal(t, now.Add(29*time.Minute), nextRun)

	// Skips missed downtime intervals instead of emitting a burst in the past.
	stale := now.Add(-3 * time.Hour)
	nextSched, nextRun = ComputeNextScheduledRun(stale, now, interval, 5, func() float64 { return 0.5 })
	require.True(t, nextSched.After(now))
	require.Equal(t, now.Add(30*time.Minute), nextSched)
	require.Equal(t, nextSched, nextRun)

	// Jitter clamped to never schedule in the past.
	nextSched, nextRun = ComputeNextScheduledRun(now.Add(-29*time.Minute-55*time.Second), now, interval, 5, func() float64 { return 0 })
	require.Equal(t, now.Add(5*time.Second), nextSched)
	require.Equal(t, now.Add(15*time.Second), nextRun)
}
