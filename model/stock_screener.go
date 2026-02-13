// 标准缩量回调与精准指标型图形选股公式
// 实现三阶段识别：启动→洗盘→企稳买点
package model

import (
	"math"
)

// StockData 股票数据（与main包中的结构保持一致）
type StockData struct {
	Date   string
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume int64
}

// ==================== 常量定义 ====================
const (
	// 主力成本线周期（60日均线）
	MainCostLinePeriod = 60
	// 地量比例阈值（缩量至启动阶段量能的1/3以下）
	LowVolumeRatio = 0.33
	// K线窄幅波动区间：最大涨幅≤+1.8%，最大跌幅≥-2%
	MaxRisePercent = 1.8
	MinFallPercent = -2.0
	// KDJ参数
	KDJPeriod  = 9
	KDJSmooth1 = 3
	KDJSmooth2 = 3
	// KDJ J值买点阈值（≤13）
	KDJBuyThreshold = 13.0
	// 有效跌破阈值（收盘价低于成本线的百分比，超过此值视为有效跌破）
	EffectiveBreakThreshold = -0.02 // -2%
	// 支撑判断阈值（收盘价在成本线附近的百分比范围）
	SupportRangePercent = 0.03 // ±3%
)

// ==================== 数据结构 ====================
// PhaseType 阶段类型
type PhaseType int

const (
	PhaseNone      PhaseType = iota
	PhaseLaunch              // 启动阶段
	PhaseWashout             // 洗盘阶段
	PhaseStabilize           // 企稳买点阶段
)

// PhaseInfo 阶段信息
type PhaseInfo struct {
	Type      PhaseType `json:"type"`
	StartIdx  int       `json:"start_idx"`
	EndIdx    int       `json:"end_idx"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Details   string    `json:"details"`
}

// BuyPointSignal 买点信号
type BuyPointSignal struct {
	Code          string      `json:"code"`
	Date          string      `json:"date"`
	Index         int         `json:"index"`
	Price         float64     `json:"price"`
	Volume        int64       `json:"volume"`
	MA60          float64     `json:"ma60"`
	KDJ_J         float64     `json:"kdj_j"`
	Amplitude     float64     `json:"amplitude"`      // 振幅百分比
	VolumeRatio   float64     `json:"volume_ratio"`   // 当前成交量/启动阶段平均成交量
	IsValid       bool        `json:"is_valid"`       // 是否满足四要素
	Reason        string      `json:"reason"`         // 原因说明
	PhaseSequence []PhaseInfo `json:"phase_sequence"` // 三阶段序列
}

// StockAnalysis 股票分析结果
type StockAnalysis struct {
	Code            string           `json:"code"`
	HasPattern      bool             `json:"has_pattern"`       // 是否存在三阶段模式
	BuyPointSignals []BuyPointSignal `json:"buy_point_signals"` // 买点信号列表
	Phases          []PhaseInfo      `json:"phases"`            // 所有阶段信息
}

// ==================== 技术指标计算 ====================

// CalculateMA 计算移动平均线
// data: 价格数据数组
// period: 周期
// 返回：MA数组，前period-1个元素为NaN（用math.NaN()表示）
func CalculateMA(data []float64, period int) []float64 {
	ma := make([]float64, len(data))
	for i := 0; i < len(data); i++ {
		if i < period-1 {
			ma[i] = math.NaN()
		} else {
			sum := 0.0
			for j := i - period + 1; j <= i; j++ {
				sum += data[j]
			}
			ma[i] = sum / float64(period)
		}
	}
	return ma
}

// CalculateKDJ 计算KDJ指标
// highs: 最高价数组
// lows: 最低价数组
// closes: 收盘价数组
// period: RSV周期（默认9）
// smooth1: K值平滑参数（默认3）
// smooth2: D值平滑参数（默认3）
// 返回：K, D, J数组
func CalculateKDJ(highs, lows, closes []float64, period, smooth1, smooth2 int) ([]float64, []float64, []float64) {
	if len(highs) != len(lows) || len(highs) != len(closes) {
		return nil, nil, nil
	}

	n := len(closes)
	k := make([]float64, n)
	d := make([]float64, n)
	j := make([]float64, n)
	rsv := make([]float64, n)

	for i := 0; i < n; i++ {
		if i < period-1 {
			rsv[i] = math.NaN()
			k[i] = math.NaN()
			d[i] = math.NaN()
			j[i] = math.NaN()
		} else {
			// 计算最近N日的最高价和最低价
			highest := highs[i]
			lowest := lows[i]
			for j := i - period + 1; j <= i; j++ {
				if highs[j] > highest {
					highest = highs[j]
				}
				if lows[j] < lowest {
					lowest = lows[j]
				}
			}

			// 计算RSV
			if highest == lowest {
				rsv[i] = 50.0
			} else {
				rsv[i] = ((closes[i] - lowest) / (highest - lowest)) * 100.0
			}

			// 计算K值
			if i == period-1 {
				k[i] = 50.0 // 初始K值
			} else {
				prevK := k[i-1]
				if math.IsNaN(prevK) {
					prevK = 50.0
				}
				// K = (2*前K + RSV) / 3
				k[i] = (float64(smooth1-1)*prevK + rsv[i]) / float64(smooth1)
			}

			// 计算D值
			if i == period-1 {
				d[i] = 50.0 // 初始D值
			} else {
				prevD := d[i-1]
				if math.IsNaN(prevD) {
					prevD = 50.0
				}
				// D = (2*前D + K) / 3
				d[i] = (float64(smooth2-1)*prevD + k[i]) / float64(smooth2)
			}

			// 计算J值：J = 3*K - 2*D
			j[i] = 3*k[i] - 2*d[i]
		}
	}

	return k, d, j
}

// ==================== 阶段识别 ====================

// IsYangCandle 判断是否为阳线
func IsYangCandle(open, close float64) bool {
	return close > open
}

// IsVolumeSurge 判断是否放量
// currentVolume: 当前成交量
// avgVolume: 平均成交量（如最近20日平均）
// surgeRatio: 放量倍数阈值（默认1.5倍）
func IsVolumeSurge(currentVolume int64, avgVolume float64, surgeRatio float64) bool {
	if avgVolume == 0 {
		return false
	}
	return float64(currentVolume) >= avgVolume*surgeRatio
}

// IsBreakthrough 判断是否突破主力成本线
// close: 收盘价
// ma60: 60日均线值
// prevClose: 前一日收盘价
// prevMA60: 前一日60日均线值
func IsBreakthrough(close, ma60, prevClose, prevMA60 float64) bool {
	// 当前收盘价在成本线之上，且前一日收盘价在成本线之下
	return !math.IsNaN(ma60) && !math.IsNaN(prevMA60) &&
		close > ma60 && prevClose <= prevMA60
}

// DetectLaunchPhase 识别启动阶段（从前往后扫描，找到窗口内第一次出现启动的日期）
// 条件：放量阳线突破主力成本线（MA60）
// startIdx、endIdx：搜索窗口 [startIdx, endIdx]，按时间从前往后
func DetectLaunchPhase(data []StockData, ma60 []float64, startIdx, endIdx int) (int, bool) {
	if startIdx < MainCostLinePeriod || endIdx >= len(data) || startIdx > endIdx {
		return -1, false
	}

	// 从窗口起点往后再到窗口终点，按时间从前往后查找第一个启动日
	for i := startIdx; i <= endIdx; i++ {
		if math.IsNaN(ma60[i]) || math.IsNaN(ma60[i-1]) {
			continue
		}

		// 放量参考：当日之前的 20 日平均成交量（从前往后算，用“过去”的量做基准）
		avgStart := i - 20
		if avgStart < 0 {
			avgStart = 0
		}
		volumeSum := int64(0)
		for j := avgStart; j < i; j++ {
			volumeSum += data[j].Volume
		}
		volumeCount := i - avgStart
		if volumeCount == 0 {
			continue
		}
		avgVolume := float64(volumeSum) / float64(volumeCount)

		// 检查是否为放量阳线突破
		if IsYangCandle(data[i].Open, data[i].Close) &&
			IsVolumeSurge(data[i].Volume, avgVolume, 1.5) &&
			IsBreakthrough(data[i].Close, ma60[i], data[i-1].Close, ma60[i-1]) {
			return i, true
		}
	}

	return -1, false
}

// IsEffectiveBreakdown 判断是否有效跌破
// close: 收盘价
// ma60: 60日均线值
func IsEffectiveBreakdown(close, ma60 float64) bool {
	if math.IsNaN(ma60) || ma60 == 0 {
		return false
	}
	// 收盘价低于成本线的百分比
	ratio := (close - ma60) / ma60
	return ratio < EffectiveBreakThreshold
}

// DetectWashoutPhase 识别洗盘阶段
// 条件：股价冲高后回调，成交量持续萎缩至地量，未有效跌破主力成本线
func DetectWashoutPhase(data []StockData, ma60 []float64, launchIdx int, endIdx int) (int, bool) {
	if launchIdx < 0 || launchIdx >= len(data)-1 || endIdx <= launchIdx {
		return -1, false
	}

	// 计算启动阶段的平均成交量
	launchVolumeSum := int64(0)
	launchVolumeCount := 0
	for i := launchIdx; i < len(data) && i <= launchIdx+5; i++ {
		launchVolumeSum += data[i].Volume
		launchVolumeCount++
	}
	launchAvgVolume := float64(launchVolumeSum) / float64(launchVolumeCount)

	// 找到最高点（启动后的峰值）
	maxPrice := data[launchIdx].Close
	maxIdx := launchIdx
	for i := launchIdx + 1; i <= endIdx && i < len(data); i++ {
		if data[i].High > maxPrice {
			maxPrice = data[i].High
			maxIdx = i
		}
	}

	// 从最高点开始，检查是否满足洗盘条件
	// 1. 成交量持续萎缩至地量（缩量至启动阶段量能的1/3以下）
	// 2. 未有效跌破主力成本线
	consecutiveLowVolume := 0
	requiredConsecutiveDays := 3 // 至少连续3天满足条件

	for i := maxIdx + 1; i <= endIdx && i < len(data); i++ {
		if math.IsNaN(ma60[i]) {
			continue
		}

		// 检查是否有效跌破
		if IsEffectiveBreakdown(data[i].Close, ma60[i]) {
			// 如果有效跌破，洗盘阶段结束（失败）
			return -1, false
		}

		// 检查成交量是否萎缩至地量
		currentVolumeRatio := float64(data[i].Volume) / launchAvgVolume
		if currentVolumeRatio <= LowVolumeRatio {
			consecutiveLowVolume++
			if consecutiveLowVolume >= requiredConsecutiveDays {
				// 找到洗盘阶段的结束点
				return i, true
			}
		} else {
			consecutiveLowVolume = 0
		}
	}

	return -1, false
}

// ==================== 买点确认：四要素共振 ====================

// CheckBuyPointConditions 检查买点四要素
// 1. 成交量处于地量状态
// 2. K线处于小阴小阳窄幅波动区间（最大涨幅≤+1.8%，最大跌幅≥-2%）
// 3. 短期指标勾到大负值（KDJ的J值≤13）
// 4. 股价获得主力成本线的有效支撑
func CheckBuyPointConditions(data []StockData, idx int, ma60 []float64, kdjJ []float64, launchAvgVolume float64) (bool, string) {
	if idx < 0 || idx >= len(data) {
		return false, "索引越界"
	}

	reasons := []string{}
	allMet := true

	// 要素1：成交量处于地量状态
	currentVolumeRatio := float64(data[idx].Volume) / launchAvgVolume
	if currentVolumeRatio <= LowVolumeRatio {
		reasons = append(reasons, "✓成交量处于地量状态")
	} else {
		allMet = false
		reasons = append(reasons, "✗成交量未达地量状态")
	}

	// 要素2：K线处于小阴小阳窄幅波动区间
	// 计算涨跌幅：(收盘价-开盘价)/开盘价 * 100
	changePercent := ((data[idx].Close - data[idx].Open) / data[idx].Open) * 100.0

	if changePercent <= MaxRisePercent && changePercent >= MinFallPercent {
		reasons = append(reasons, "✓K线处于窄幅波动区间")
	} else {
		allMet = false
		reasons = append(reasons, "✗K线波动超出范围")
	}

	// 要素3：短期指标勾到大负值（KDJ的J值≤-13）
	if !math.IsNaN(kdjJ[idx]) && kdjJ[idx] <= KDJBuyThreshold {
		reasons = append(reasons, "✓KDJ J值≤-13")
	} else {
		allMet = false
		if math.IsNaN(kdjJ[idx]) {
			reasons = append(reasons, "✗KDJ J值无效")
		} else {
			reasons = append(reasons, "✗KDJ J值未达阈值")
		}
	}

	// 要素4：股价获得主力成本线的有效支撑
	// 收盘价在成本线附近（±3%范围内）
	if !math.IsNaN(ma60[idx]) && ma60[idx] > 0 {
		supportRange := ma60[idx] * SupportRangePercent
		priceDiff := data[idx].Close - ma60[idx]
		if priceDiff >= -supportRange && priceDiff <= supportRange {
			reasons = append(reasons, "✓股价获得成本线支撑")
		} else {
			allMet = false
			reasons = append(reasons, "✗股价未获成本线支撑")
		}
	} else {
		allMet = false
		reasons = append(reasons, "✗成本线数据无效")
	}

	reasonStr := ""
	for _, r := range reasons {
		reasonStr += r + "; "
	}

	return allMet, reasonStr
}

// ==================== 主分析函数 ====================

// ScreenerOptions 选股可选参数
type ScreenerOptions struct {
	SearchWindow       int // 扫描窗口（交易日天数），默认 60
	BuyPointWithinDays int // 只保留最近 N 天内的买点，默认 3
}

// defaultScreenerOptions 返回默认选股参数
func defaultScreenerOptions() ScreenerOptions {
	return ScreenerOptions{
		SearchWindow:       60,
		BuyPointWithinDays: 3,
	}
}

// AnalyzeStock 分析股票，识别三阶段模式和买点。opts 传 nil 时使用默认参数
func AnalyzeStock(code string, data []StockData, opts *ScreenerOptions) StockAnalysis {
	if opts == nil {
		def := defaultScreenerOptions()
		opts = &def
	}
	if opts.SearchWindow <= 0 {
		opts.SearchWindow = defaultScreenerOptions().SearchWindow
	}
	if opts.BuyPointWithinDays <= 0 {
		opts.BuyPointWithinDays = defaultScreenerOptions().BuyPointWithinDays
	}

	analysis := StockAnalysis{
		Code:            code,
		HasPattern:      false,
		BuyPointSignals: []BuyPointSignal{},
		Phases:          []PhaseInfo{},
	}

	if len(data) < MainCostLinePeriod+20 {
		return analysis // 数据不足
	}

	// 提取价格数据
	closes := make([]float64, len(data))
	highs := make([]float64, len(data))
	lows := make([]float64, len(data))
	for i := 0; i < len(data); i++ {
		closes[i] = data[i].Close
		highs[i] = data[i].High
		lows[i] = data[i].Low
	}

	// 计算技术指标
	ma60 := CalculateMA(closes, MainCostLinePeriod)
	_, _, j := CalculateKDJ(highs, lows, closes, KDJPeriod, KDJSmooth1, KDJSmooth2)

	// 按时间从前往后查找三阶段模式：在窗口内先找启动，再找洗盘，再找买点
	lastIdx := len(data) - 1
	searchWindow := opts.SearchWindow
	windowStartIdx := lastIdx - searchWindow
	if windowStartIdx < MainCostLinePeriod {
		windowStartIdx = MainCostLinePeriod
	}

	// 从窗口起点到终点，按时间从前往后找第一个启动日
	launchIdx, hasLaunch := DetectLaunchPhase(data, ma60, windowStartIdx, lastIdx)
	if !hasLaunch {
		return analysis
	}

	// 洗盘阶段：在启动日之后、到最近一天之间，按时间从前往后识别
	washoutEndIdx, hasWashout := DetectWashoutPhase(data, ma60, launchIdx, lastIdx)
	if !hasWashout {
		return analysis
	}

	// 计算启动阶段的平均成交量（用于判断地量）
	launchVolumeSum := int64(0)
	launchVolumeCount := 0
	for i := launchIdx; i < len(data) && i <= launchIdx+5; i++ {
		launchVolumeSum += data[i].Volume
		launchVolumeCount++
	}
	launchAvgVolume := float64(launchVolumeSum) / float64(launchVolumeCount)

	// 记录阶段信息
	phases := []PhaseInfo{
		{
			Type:      PhaseLaunch,
			StartIdx:  launchIdx,
			EndIdx:    launchIdx,
			StartDate: data[launchIdx].Date,
			EndDate:   data[launchIdx].Date,
			Details:   "放量阳线突破主力成本线",
		},
		{
			Type:      PhaseWashout,
			StartIdx:  launchIdx + 1,
			EndIdx:    washoutEndIdx,
			StartDate: data[launchIdx+1].Date,
			EndDate:   data[washoutEndIdx].Date,
			Details:   "缩量回调，未有效跌破成本线",
		},
	}

	// 查找企稳买点阶段（洗盘结束后）
	// 检查洗盘结束后的10个交易日内是否有买点
	buyPointWindow := 10
	buyPointStartIdx := washoutEndIdx + 1
	buyPointEndIdx := buyPointStartIdx + buyPointWindow
	if buyPointEndIdx >= len(data) {
		buyPointEndIdx = len(data) - 1
	}

	for i := buyPointStartIdx; i <= buyPointEndIdx; i++ {
		isValid, reason := CheckBuyPointConditions(data, i, ma60, j, launchAvgVolume)

		// 计算振幅和成交量比例
		amplitude := ((data[i].High - data[i].Low) / data[i].Open) * 100.0
		volumeRatio := float64(data[i].Volume) / launchAvgVolume

		signal := BuyPointSignal{
			Code:          code,
			Date:          data[i].Date,
			Index:         i,
			Price:         data[i].Close,
			Volume:        data[i].Volume,
			MA60:          ma60[i],
			KDJ_J:         j[i],
			Amplitude:     amplitude,
			VolumeRatio:   volumeRatio,
			IsValid:       isValid,
			Reason:        reason,
			PhaseSequence: phases,
		}

		analysis.BuyPointSignals = append(analysis.BuyPointSignals, signal)

		if isValid {
			analysis.HasPattern = true
			// 添加企稳买点阶段
			phases = append(phases, PhaseInfo{
				Type:      PhaseStabilize,
				StartIdx:  i,
				EndIdx:    i,
				StartDate: data[i].Date,
				EndDate:   data[i].Date,
				Details:   "四要素共振买点",
			})
		}
	}

	analysis.Phases = phases

	// 只保留最近 BuyPointWithinDays 天内的买点
	cutoffIdx := lastIdx - opts.BuyPointWithinDays + 1
	if cutoffIdx < 0 {
		cutoffIdx = 0
	}
	filtered := analysis.BuyPointSignals[:0]
	for _, s := range analysis.BuyPointSignals {
		if s.Index >= cutoffIdx {
			filtered = append(filtered, s)
		}
	}
	analysis.BuyPointSignals = filtered
	// 没有有效买点的不进入列表：仅当过滤后至少有一个 IsValid 的买点才保留
	hasValid := false
	for _, s := range analysis.BuyPointSignals {
		if s.IsValid {
			hasValid = true
			break
		}
	}
	if !hasValid {
		analysis.HasPattern = false
	}

	return analysis
}
