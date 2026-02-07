# 标准缩量回调与精准指标型图形选股公式

## 概述

本模块实现了基于技术分析的三阶段选股公式，用于识别"启动→洗盘→企稳买点"的完整技术图形模式。

## 数学建模

### 1. 启动阶段识别

**条件：** 放量阳线突破主力成本线（MA60）

**数学表达式：**
```
启动条件 = IsYangCandle(open, close) 
        && IsVolumeSurge(volume, avgVolume, 1.5) 
        && IsBreakthrough(close, ma60, prevClose, prevMA60)

其中：
- IsYangCandle: close > open
- IsVolumeSurge: volume >= avgVolume × 1.5
- IsBreakthrough: close > ma60 && prevClose <= prevMA60
```

### 2. 洗盘阶段识别

**条件：** 
- 股价冲高后回调
- 成交量持续萎缩至地量（缩量至启动阶段量能的1/3以下）
- 未有效跌破主力成本线

**数学表达式：**
```
洗盘条件 = 连续N天满足：
  - volumeRatio <= 0.33 (当前成交量/启动阶段平均成交量)
  - !IsEffectiveBreakdown(close, ma60)

其中：
- volumeRatio = currentVolume / launchAvgVolume
- IsEffectiveBreakdown: (close - ma60) / ma60 < -0.02
```

### 3. 企稳买点阶段识别（四要素共振）

**四要素：**

1. **成交量处于地量状态**
   ```
   volumeRatio <= 0.33
   ```

2. **K线处于小阴小阳窄幅波动区间**
   ```
   -2% <= changePercent <= +1.8%
   其中：changePercent = (close - open) / open × 100
   ```

3. **短期指标勾到大负值**
   ```
   KDJ_J <= -13
   ```

4. **股价获得主力成本线的有效支撑**
   ```
   |close - ma60| <= ma60 × 0.03
   ```

**买点确认：**
```
BuyPoint = 要素1 && 要素2 && 要素3 && 要素4
```

## 技术指标计算

### MA60（60日均线）
```
MA60[i] = Σ(close[j]) / 60, j ∈ [i-59, i]
```

### KDJ指标
```
RSV[i] = (close[i] - lowest[i-8:i]) / (highest[i-8:i] - lowest[i-8:i]) × 100
K[i] = (2 × K[i-1] + RSV[i]) / 3
D[i] = (2 × D[i-1] + K[i]) / 3
J[i] = 3 × K[i] - 2 × D[i]
```

## API使用

### 单个股票分析
```
GET /api/screen?code=000001
```

### 扫描所有股票
```
GET /api/screen
```

### 响应格式
```json
{
  "success": true,
  "count": 1,
  "results": [
    {
      "code": "000001",
      "has_pattern": true,
      "buy_point_signals": [
        {
          "code": "000001",
          "date": "2025-06-20",
          "index": 100,
          "price": 21.17,
          "volume": 86276,
          "ma60": 19.96,
          "kdj_j": -10.77,
          "amplitude": 4.10,
          "volume_ratio": 0.25,
          "is_valid": true,
          "reason": "✓成交量处于地量状态; ✓K线处于窄幅波动区间; ✓KDJ J值≤-13; ✓股价获得成本线支撑; ",
          "phase_sequence": [...]
        }
      ],
      "phases": [...]
    }
  ]
}
```

## 参数配置

可在 `stock_screener.go` 中调整以下常量：

- `MainCostLinePeriod = 60` - 主力成本线周期
- `LowVolumeRatio = 0.33` - 地量比例阈值
- `MaxRisePercent = 1.8` - 最大涨幅限制
- `MinFallPercent = -2.0` - 最大跌幅限制
- `KDJBuyThreshold = 13.0` - KDJ J值买点阈值
- `EffectiveBreakThreshold = -0.02` - 有效跌破阈值
- `SupportRangePercent = 0.03` - 支撑判断范围

## 使用示例

```go
import "infiveminutes/ttss/model"

// 读取股票数据
data := []model.StockData{...}

// 分析股票
analysis := model.AnalyzeStock("000001", data)

// 检查是否有买点
if analysis.HasPattern {
    for _, signal := range analysis.BuyPointSignals {
        if signal.IsValid {
            fmt.Printf("买点信号：%s, 价格：%.2f\n", signal.Date, signal.Price)
        }
    }
}
```
