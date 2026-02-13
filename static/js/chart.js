// 股票 K 线图 + 成交量图可视化脚本

// 全局变量
let klineChart, volumeChart, kdjChart;
let stockData = [];
let currentStockCode = '000001';
/** 选股结果缓存：code -> { buy_point_signals, ... }，用于点击代码时在 K 线图标注买点 */
let screenerResultsByCode = {};
/** 股票简称：code -> name，来自 /api/stocks 的 names 字段 */
let stockNames = {};

function getStockLabel(code) {
    if (!code) return '';
    var name = stockNames[code];
    return name ? code + ' ' + name : code;
}

// 初始化图表
// chartOptions 可选：{ buyPointSignals: [{ date, index, price, is_valid }, ...] }，来自策略选股时传入；点「加载」不传则无买点标记
async function initCharts(stockCode, chartOptions) {
    // 检查 ECharts 是否加载
    if (typeof echarts === 'undefined') {
        document.body.innerHTML = '<div style="text-align:center;padding:50px;color:red;">错误：ECharts 未加载，请确保 /static/js/echarts.min.js 文件存在</div>';
        return;
    }

    // 更新状态提示
    const statusMsg = document.getElementById('statusMsg');
    statusMsg.textContent = '正在加载数据...';
    statusMsg.className = 'status-msg';

    // 获取数据
    try {
        const response = await fetch(`/api/stock?code=${stockCode}`);
        if (!response.ok) {
            throw new Error(`HTTP错误: ${response.status}`);
        }
        const result = await response.json();
        
        if (result.error) {
            throw new Error(result.error);
        }
        
        stockData = result.data || [];
        
        if (stockData.length === 0) {
            statusMsg.textContent = '错误：没有股票数据';
            statusMsg.className = 'status-msg error';
            return;
        }
        
        statusMsg.textContent = '成功加载 ' + getStockLabel(stockCode) + '，共 ' + stockData.length + ' 条数据';
        statusMsg.className = 'status-msg success';
    } catch (error) {
        statusMsg.textContent = `错误：${error.message}`;
        statusMsg.className = 'status-msg error';
        console.error('获取股票数据失败:', error);
        return;
    }

    // 准备 K 线图数据（candlestick 格式：[开盘, 收盘, 最低, 最高]）
    const klineData = stockData.map(item => [item.open, item.close, item.low, item.high]);
    const dates = stockData.map(item => item.date);
    const volumes = stockData.map(item => item.volume);
    const closes = stockData.map(item => item.close);
    const highs = stockData.map(item => item.high);
    const lows = stockData.map(item => item.low);

    // 计算均线
    function calculateMA(data, period) {
        const ma = [];
        for (let i = 0; i < data.length; i++) {
            if (i < period - 1) {
                ma.push(null); // 数据不足时返回null
            } else {
                let sum = 0;
                for (let j = i - period + 1; j <= i; j++) {
                    sum += data[j];
                }
                ma.push(sum / period);
            }
        }
        return ma;
    }
    
    // 白线：20日均线
    const ma20 = calculateMA(closes, 20);
    // 黄线：60日均线
    const ma60 = calculateMA(closes, 60);
    
    // 计算KDJ指标
    function calculateKDJ(highs, lows, closes, period = 9) {
        const kdj = { k: [], d: [], j: [] };
        const rsv = [];
        
        // 计算RSV
        for (let i = 0; i < closes.length; i++) {
            if (i < period - 1) {
                rsv.push(null);
                kdj.k.push(null);
                kdj.d.push(null);
                kdj.j.push(null);
            } else {
                // 找到最近N日的最高价和最低价
                let highest = highs[i];
                let lowest = lows[i];
                for (let j = i - period + 1; j <= i; j++) {
                    if (highs[j] > highest) highest = highs[j];
                    if (lows[j] < lowest) lowest = lows[j];
                }
                
                // 计算RSV
                const rsvValue = highest === lowest ? 50 : ((closes[i] - lowest) / (highest - lowest)) * 100;
                rsv.push(rsvValue);
                
                // 计算K值
                let kValue;
                if (i === period - 1) {
                    kValue = 50; // 初始K值
                } else {
                    const prevK = kdj.k[i - 1] !== null && kdj.k[i - 1] !== undefined ? kdj.k[i - 1] : 50;
                    kValue = (2 * prevK + rsvValue) / 3;
                }
                kdj.k.push(kValue);
                
                // 计算D值
                let dValue;
                if (i === period - 1) {
                    dValue = 50; // 初始D值
                } else {
                    const prevD = kdj.d[i - 1] !== null && kdj.d[i - 1] !== undefined ? kdj.d[i - 1] : 50;
                    dValue = (2 * prevD + kValue) / 3;
                }
                kdj.d.push(dValue);
                
                // 计算J值
                const jValue = 3 * kValue - 2 * dValue;
                kdj.j.push(jValue);
            }
        }
        
        return kdj;
    }
    
    const kdj = calculateKDJ(highs, lows, closes, 9);
    
    // 检查KDJ数据的范围，确保Y轴能正确显示
    const validK = kdj.k.filter(v => v !== null && v !== undefined);
    const validD = kdj.d.filter(v => v !== null && v !== undefined);
    const validJ = kdj.j.filter(v => v !== null && v !== undefined);
    
    if (validK.length > 0) {
        const minK = Math.min(...validK);
        const maxK = Math.max(...validK);
        const minD = Math.min(...validD);
        const maxD = Math.max(...validD);
        const minJ = Math.min(...validJ);
        const maxJ = Math.max(...validJ);
        const minValue = Math.min(minK, minD, minJ);
        const maxValue = Math.max(maxK, maxD, maxJ);
        console.log('KDJ数据范围 - K:', minK.toFixed(2), '~', maxK.toFixed(2), 
                    'D:', minD.toFixed(2), '~', maxD.toFixed(2),
                    'J:', minJ.toFixed(2), '~', maxJ.toFixed(2),
                    '总体范围:', minValue.toFixed(2), '~', maxValue.toFixed(2));
    }

    // 创建或更新 K 线图
    const klineDom = document.getElementById('klineChart');
    if (klineChart) {
        klineChart.dispose();
    }
    klineChart = echarts.init(klineDom);
    
    const klineOption = {
        backgroundColor: '#000000',
        title: {
            text: getStockLabel(stockCode) + ' K 线图',
            left: 'center',
            textStyle: { fontSize: 16, color: '#ffffff' }
        },
        tooltip: {
            trigger: 'axis',
            axisPointer: { 
                type: 'cross',
                crossStyle: {
                    color: '#666',
                    width: 1,
                    type: 'dashed'
                }
            },
            backgroundColor: 'rgba(0, 0, 0, 0.8)',
            textStyle: { color: '#fff' },
            formatter: function(params) {
                let result = '';
                const dataIndex = params[0].dataIndex;
                const data = stockData[dataIndex];
                const volumeInWan = (data.volume / 10000).toFixed(2);
                
                result += '日期: ' + data.date + '<br/>';
                result += '开盘: ' + data.open.toFixed(3) + '<br/>';
                result += '最高: ' + data.high.toFixed(3) + '<br/>';
                result += '最低: ' + data.low.toFixed(3) + '<br/>';
                result += '收盘: ' + data.close.toFixed(3) + '<br/>';
                
                // 计算涨跌幅
                let changePercent = '';
                if (dataIndex > 0) {
                    const prevClose = stockData[dataIndex - 1].close;
                    const change = data.close - prevClose;
                    const percent = (change / prevClose) * 100;
                    const sign = change >= 0 ? '+' : '';
                    changePercent = sign + change.toFixed(3) + ' (' + sign + percent.toFixed(2) + '%)';
                } else {
                    changePercent = '-';
                }
                result += '涨跌: ' + changePercent + '<br/>';
                
                result += '成交量: ' + volumeInWan + ' 万<br/>';
                
                // 添加均线信息
                params.forEach(function(item) {
                    if (item.seriesName === 'MA20' && item.value !== null && item.value !== undefined && typeof item.value === 'number') {
                        result += 'MA20: ' + item.value.toFixed(3) + '<br/>';
                    }
                    if (item.seriesName === 'MA60' && item.value !== null && item.value !== undefined && typeof item.value === 'number') {
                        result += 'MA60: ' + item.value.toFixed(3) + '<br/>';
                    }
                });
                
                return result;
            }
        },
        grid: {
            left: '10%',
            right: '10%',
            bottom: '15%',
            top: '15%'
        },
        xAxis: {
            type: 'category',
            data: dates,
            scale: true,
            boundaryGap: false,
            axisLine: { onZero: false, lineStyle: { color: '#666' } },
            axisLabel: { color: '#999' },
            splitLine: { show: false },
            min: 'dataMin',
            max: 'dataMax'
        },
        yAxis: {
            scale: true,
            splitArea: { show: true, areaStyle: { color: ['rgba(255,255,255,0.02)', 'rgba(255,255,255,0.05)'] } },
            axisLine: { lineStyle: { color: '#666' } },
            axisLabel: { color: '#999' },
            splitLine: { lineStyle: { color: '#333' } }
        },
        dataZoom: [
            {
                type: 'inside',
                start: 0,
                end: 100
            },
            {
                show: true,
                type: 'slider',
                top: '90%',
                start: 0,
                end: 100,
                textStyle: { color: '#999' },
                borderColor: '#666',
                fillerColor: 'rgba(102, 102, 102, 0.3)',
                handleStyle: { color: '#999' },
                dataBackground: { lineStyle: { color: '#666' }, areaStyle: { color: '#333' } },
                selectedDataBackground: { lineStyle: { color: '#999' }, areaStyle: { color: '#555' } }
            }
        ],
        series: [
            (function() {
                const candlestickSeries = {
                    name: 'K 线',
                    type: 'candlestick',
                    data: klineData,
                    itemStyle: {
                        color: '#ef4136',      // 阳线颜色（红）
                        color0: '#39b54a',     // 阴线颜色（绿）
                        borderColor: '#ef4136',
                        borderColor0: '#39b54a'
                    }
                };
                // 策略选股传入的买点：在 K 线上标注
                const buyPointSignals = (chartOptions && chartOptions.buyPointSignals) || [];
                const validSignals = buyPointSignals.filter(function(s) { return s.is_valid; });
                if (validSignals.length > 0) {
                    candlestickSeries.markPoint = {
                        symbol: 'pin',
                        symbolSize: 36,
                        label: { show: true, formatter: '买', color: '#fff', fontSize: 11 },
                        itemStyle: { color: '#f4e925' },
                        data: validSignals
                            .filter(function(s) { return s.index >= 0 && s.index < klineData.length; })
                            .map(function(s) {
                                return { coord: [s.index, s.price], value: '买' };
                            })
                    };
                }
                return candlestickSeries;
            })(),
            {
                name: 'MA20',
                type: 'line',
                data: ma20,
                smooth: true,
                lineStyle: {
                    color: '#FFFFFF',
                    width: 1
                },
                symbol: 'none',
                z: 10
            },
            {
                name: 'MA60',
                type: 'line',
                data: ma60,
                smooth: true,
                lineStyle: {
                    color: '#FFFF00',
                    width: 1
                },
                symbol: 'none',
                z: 10
            }
        ]
    };
    klineChart.setOption(klineOption);

    // 创建或更新成交量图
    const volumeDom = document.getElementById('volumeChart');
    if (volumeChart) {
        volumeChart.dispose();
    }
    volumeChart = echarts.init(volumeDom);
    
    // 计算成交量柱状图颜色（与 K 线一致）
    const volumeColors = stockData.map((item, index) => {
        return item.close >= item.open ? '#ef4136' : '#39b54a';
    });

    const volumeOption = {
        backgroundColor: '#000000',
        title: {
            text: getStockLabel(stockCode) + ' 成交量',
            left: 'center',
            textStyle: { fontSize: 16, color: '#ffffff' }
        },
        tooltip: {
            trigger: 'axis',
            axisPointer: { 
                type: 'cross',
                crossStyle: {
                    color: '#666',
                    width: 1,
                    type: 'dashed'
                }
            },
            backgroundColor: 'rgba(0, 0, 0, 0.8)',
            textStyle: { color: '#fff' },
            formatter: function(params) {
                const dataIndex = params[0].dataIndex;
                const data = stockData[dataIndex];
                const volumeInWan = (data.volume / 10000).toFixed(2);
                return '日期: ' + data.date + '<br/>' +
                       '成交量: ' + volumeInWan + ' 万';
            }
        },
        grid: {
            left: '10%',
            right: '10%',
            bottom: '15%',
            top: '15%'
        },
        xAxis: {
            type: 'category',
            data: dates,
            scale: true,
            boundaryGap: false,
            axisLine: { onZero: false, lineStyle: { color: '#666' } },
            axisLabel: { color: '#999' },
            splitLine: { show: false },
            min: 'dataMin',
            max: 'dataMax'
        },
        yAxis: {
            type: 'value',
            name: '成交量(万)',
            nameTextStyle: { color: '#999' },
            axisLine: { lineStyle: { color: '#666' } },
            axisLabel: {
                color: '#999',
                formatter: function(value) {
                    return value.toFixed(0);
                }
            },
            splitLine: { lineStyle: { color: '#333' } }
        },
        dataZoom: [
            {
                type: 'inside',
                start: 0,
                end: 100
            },
            {
                show: true,
                type: 'slider',
                top: '90%',
                start: 0,
                end: 100,
                textStyle: { color: '#999' },
                borderColor: '#666',
                fillerColor: 'rgba(102, 102, 102, 0.3)',
                handleStyle: { color: '#999' },
                dataBackground: { lineStyle: { color: '#666' }, areaStyle: { color: '#333' } },
                selectedDataBackground: { lineStyle: { color: '#999' }, areaStyle: { color: '#555' } }
            }
        ],
        series: [
            {
                name: '成交量',
                type: 'bar',
                data: volumes.map((vol, idx) => ({
                    value: vol / 10000,  // 转换为万单位
                    itemStyle: { color: volumeColors[idx] }
                }))
            }
        ]
    };
    volumeChart.setOption(volumeOption);

    // 创建或更新 KDJ 指标图
    const kdjDom = document.getElementById('kdjChart');
    console.log('查找KDJ容器:', kdjDom);
    
    if (!kdjDom) {
        console.error('KDJ图表容器未找到，请检查HTML中是否有id="kdjChart"的元素');
    } else {
        console.log('找到KDJ容器，开始初始化');
        // 确保容器可见
        kdjDom.style.display = 'block';
        kdjDom.style.visibility = 'visible';
        kdjDom.style.height = '200px';
        kdjDom.style.width = '100%';
        kdjDom.style.minHeight = '200px';
        
        if (kdjChart) {
            console.log('销毁旧的KDJ图表');
            kdjChart.dispose();
            kdjChart = null;
        }
        
        try {
            kdjChart = echarts.init(kdjDom);
            console.log('KDJ图表初始化结果:', kdjChart);
            if (!kdjChart) {
                console.error('KDJ图表初始化失败');
            } else {
                console.log('KDJ图表初始化成功');
            }
        } catch (e) {
            console.error('KDJ图表初始化异常:', e);
        }
    }
    
    const kdjOption = {
        backgroundColor: '#000000',
        title: {
            text: getStockLabel(stockCode) + ' KDJ指标',
            left: 'center',
            textStyle: { fontSize: 16, color: '#ffffff' }
        },
        tooltip: {
            trigger: 'axis',
            axisPointer: { 
                type: 'cross',
                crossStyle: {
                    color: '#666',
                    width: 1,
                    type: 'dashed'
                }
            },
            backgroundColor: 'rgba(0, 0, 0, 0.8)',
            textStyle: { color: '#fff' },
            formatter: function(params) {
                let result = '';
                if (!params || !params[0] || params[0].dataIndex === undefined) {
                    return '';
                }
                const dataIndex = params[0].dataIndex;
                const data = stockData[dataIndex];
                if (!data) {
                    return '';
                }
                result += '日期: ' + data.date + '<br/>';
                params.forEach(function(item) {
                    if (item && item.value !== null && item.value !== undefined && typeof item.value === 'number') {
                        result += item.seriesName + ': ' + item.value.toFixed(2) + '<br/>';
                    }
                });
                return result;
            }
        },
        grid: {
            left: '10%',
            right: '10%',
            bottom: '15%',
            top: '15%'
        },
        xAxis: {
            type: 'category',
            data: dates,
            scale: true,
            boundaryGap: false,
            axisLine: { onZero: false, lineStyle: { color: '#666' } },
            axisLabel: { color: '#999' },
            splitLine: { show: false },
            min: 'dataMin',
            max: 'dataMax'
        },
        yAxis: {
            type: 'value',
            scale: true,  // 使用scale模式，自动适应数据范围
            axisLine: { lineStyle: { color: '#666' } },
            axisLabel: { color: '#999' },
            splitLine: { 
                show: true,
                lineStyle: { 
                    color: '#333',
                    type: 'dashed'
                }
            },
            // 添加参考线：0、20、50、80、100
            splitArea: {
                show: true,
                areaStyle: {
                    color: [
                        { color: 'rgba(255, 0, 0, 0.05)' },  // 超卖区域（0-20）
                        { color: 'rgba(255, 255, 0, 0.05)' }, // 中性区域（20-80）
                        { color: 'rgba(0, 255, 0, 0.05)' }   // 超买区域（80-100）
                    ]
                }
            }
        },
        dataZoom: [
            {
                type: 'inside',
                start: 0,
                end: 100
            },
            {
                show: true,
                type: 'slider',
                top: '90%',
                start: 0,
                end: 100,
                textStyle: { color: '#999' },
                borderColor: '#666',
                fillerColor: 'rgba(102, 102, 102, 0.3)',
                handleStyle: { color: '#999' },
                dataBackground: { lineStyle: { color: '#666' }, areaStyle: { color: '#333' } },
                selectedDataBackground: { lineStyle: { color: '#999' }, areaStyle: { color: '#555' } }
            }
        ],
        series: [
            {
                name: 'K',
                type: 'line',
                data: kdj.k,
                smooth: false,
                lineStyle: {
                    color: '#FFD700',
                    width: 1
                },
                symbol: 'none',
                z: 10,
                connectNulls: false
            },
            {
                name: 'D',
                type: 'line',
                data: kdj.d,
                smooth: false,
                lineStyle: {
                    color: '#00BFFF',
                    width: 1
                },
                symbol: 'none',
                z: 10,
                connectNulls: false
            },
            {
                name: 'J',
                type: 'line',
                data: kdj.j,
                smooth: false,
                lineStyle: {
                    color: '#FF69B4',
                    width: 1
                },
                symbol: 'none',
                z: 10,
                connectNulls: false
            }
        ]
    };
    
    // 只有在kdjChart成功初始化后才设置选项
    if (kdjChart) {
        try {
            console.log('开始设置KDJ图表选项，数据长度:', kdj.k.length);
            kdjChart.setOption(kdjOption);
            const validK = kdj.k.filter(v => v !== null && v !== undefined);
            const validD = kdj.d.filter(v => v !== null && v !== undefined);
            const validJ = kdj.j.filter(v => v !== null && v !== undefined);
            console.log('KDJ图表设置完成，有效数据点数量 - K:', validK.length, 'D:', validD.length, 'J:', validJ.length);
            
            // 确保图表渲染
            setTimeout(() => {
                if (kdjChart) {
                    kdjChart.resize();
                    console.log('KDJ图表resize完成，图表应该已显示');
                }
            }, 300);
        } catch (e) {
            console.error('KDJ图表设置失败:', e);
            console.error('错误堆栈:', e.stack);
        }
    } else {
        console.warn('KDJ图表未初始化，跳过设置。kdjChart=', kdjChart);
    }

    // 联动：K 线图和成交量图的数据缩放同步
    let isUpdating = false;
    
    klineChart.on('dataZoom', function(params) {
        if (isUpdating) return;
        isUpdating = true;
        
        const batch = params.batch || [params];
        const start = batch[0].start;
        const end = batch[0].end;
        
        volumeChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        setTimeout(() => { isUpdating = false; }, 10);
    });

    volumeChart.on('dataZoom', function(params) {
        if (isUpdating) return;
        isUpdating = true;
        
        const batch = params.batch || [params];
        const start = batch[0].start;
        const end = batch[0].end;
        
        klineChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        kdjChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        setTimeout(() => { isUpdating = false; }, 10);
    });
    
    // KDJ图表的缩放联动
    kdjChart.on('dataZoom', function(params) {
        if (isUpdating) return;
        isUpdating = true;
        
        const batch = params.batch || [params];
        const start = batch[0].start;
        const end = batch[0].end;
        
        klineChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        volumeChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        setTimeout(() => { isUpdating = false; }, 10);
    });
    
    // K线图缩放时同步KDJ
    klineChart.on('dataZoom', function(params) {
        if (isUpdating) return;
        isUpdating = true;
        
        const batch = params.batch || [params];
        const start = batch[0].start;
        const end = batch[0].end;
        
        kdjChart.dispatchAction({
            type: 'dataZoom',
            start: start,
            end: end
        });
        
        setTimeout(() => { isUpdating = false; }, 10);
    });

    // 联动：K 线图和成交量图的十字线同步（鼠标移动时）
    let isSyncingPointer = false;
    let lastSyncIndex = -1;
    
    // K 线图鼠标移动时，同步成交量图的十字线
    // 使用全局 mousemove 事件，实时响应
    klineChart.on('mousemove', function(params) {
        if (isSyncingPointer) return;
        
        // 如果参数中有 dataIndex，直接使用
        if (params.dataIndex !== undefined && params.dataIndex !== null && params.dataIndex >= 0) {
            if (params.dataIndex !== lastSyncIndex) {
                isSyncingPointer = true;
                lastSyncIndex = params.dataIndex;
                
                // 同步显示成交量图和KDJ图的十字线和提示框
                volumeChart.dispatchAction({
                    type: 'showTip',
                    seriesIndex: 0,
                    dataIndex: params.dataIndex
                });
                
                if (kdjChart) {
                    kdjChart.dispatchAction({
                        type: 'showTip',
                        seriesIndex: 0,
                        dataIndex: params.dataIndex
                    });
                }
                
                setTimeout(() => { isSyncingPointer = false; }, 0);
            }
        } else {
            // 如果没有 dataIndex，尝试从鼠标位置计算
            try {
                const pointInPixel = [params.offsetX || 0, params.offsetY || 0];
                if (pointInPixel[0] > 0 && pointInPixel[1] > 0) {
                    const pointInGrid = klineChart.convertFromPixel({xAxisIndex: 0}, pointInPixel);
                    if (pointInGrid && pointInGrid.length > 0) {
                        const dataIndex = Math.round(pointInGrid[0]);
                        if (dataIndex >= 0 && dataIndex < stockData.length && dataIndex !== lastSyncIndex) {
                            isSyncingPointer = true;
                            lastSyncIndex = dataIndex;
                            
                            volumeChart.dispatchAction({
                                type: 'showTip',
                                seriesIndex: 0,
                                dataIndex: dataIndex
                            });
                            
                            if (kdjChart) {
                                kdjChart.dispatchAction({
                                    type: 'showTip',
                                    seriesIndex: 0,
                                    dataIndex: dataIndex
                                });
                            }
                            
                            setTimeout(() => { isSyncingPointer = false; }, 0);
                        }
                    }
                }
            } catch (err) {
                // 忽略转换错误
            }
        }
    });

    // 成交量图鼠标移动时，同步 K 线图的十字线
    volumeChart.on('mousemove', function(params) {
        if (isSyncingPointer) return;
        
        // 如果参数中有 dataIndex，直接使用
        if (params.dataIndex !== undefined && params.dataIndex !== null && params.dataIndex >= 0) {
            if (params.dataIndex !== lastSyncIndex) {
                isSyncingPointer = true;
                lastSyncIndex = params.dataIndex;
                
                // 同步显示 K 线图和KDJ图的十字线和提示框
                klineChart.dispatchAction({
                    type: 'showTip',
                    seriesIndex: 0,
                    dataIndex: params.dataIndex
                });
                
                if (kdjChart) {
                    kdjChart.dispatchAction({
                        type: 'showTip',
                        seriesIndex: 0,
                        dataIndex: params.dataIndex
                    });
                }
                
                setTimeout(() => { isSyncingPointer = false; }, 0);
            }
        } else {
            // 如果没有 dataIndex，尝试从鼠标位置计算
            try {
                const pointInPixel = [params.offsetX || 0, params.offsetY || 0];
                if (pointInPixel[0] > 0 && pointInPixel[1] > 0) {
                    const pointInGrid = volumeChart.convertFromPixel({xAxisIndex: 0}, pointInPixel);
                    if (pointInGrid && pointInGrid.length > 0) {
                        const dataIndex = Math.round(pointInGrid[0]);
                        if (dataIndex >= 0 && dataIndex < stockData.length && dataIndex !== lastSyncIndex) {
                            isSyncingPointer = true;
                            lastSyncIndex = dataIndex;
                            
                            klineChart.dispatchAction({
                                type: 'showTip',
                                seriesIndex: 0,
                                dataIndex: dataIndex
                            });
                            
                            if (kdjChart) {
                                kdjChart.dispatchAction({
                                    type: 'showTip',
                                    seriesIndex: 0,
                                    dataIndex: dataIndex
                                });
                            }
                            
                            setTimeout(() => { isSyncingPointer = false; }, 0);
                        }
                    }
                }
            } catch (err) {
                // 忽略转换错误
            }
        }
    });

    // 鼠标离开图表时，隐藏其他图表的十字线
    klineChart.on('mouseout', function() {
        if (!isSyncingPointer) {
            lastSyncIndex = -1;
            volumeChart.dispatchAction({
                type: 'hideTip'
            });
            if (kdjChart) {
                kdjChart.dispatchAction({
                    type: 'hideTip'
                });
            }
        }
    });

    volumeChart.on('mouseout', function() {
        if (!isSyncingPointer) {
            lastSyncIndex = -1;
            klineChart.dispatchAction({
                type: 'hideTip'
            });
            if (kdjChart) {
                kdjChart.dispatchAction({
                    type: 'hideTip'
                });
            }
        }
    });
    
    // KDJ图鼠标移动时，同步其他图表的十字线
    if (kdjChart) {
        kdjChart.on('mousemove', function(params) {
            if (isSyncingPointer) return;
            
            // 如果参数中有 dataIndex，直接使用
            if (params.dataIndex !== undefined && params.dataIndex !== null && params.dataIndex >= 0) {
                if (params.dataIndex !== lastSyncIndex) {
                    isSyncingPointer = true;
                    lastSyncIndex = params.dataIndex;
                    
                    klineChart.dispatchAction({
                        type: 'showTip',
                        seriesIndex: 0,
                        dataIndex: params.dataIndex
                    });
                    
                    volumeChart.dispatchAction({
                        type: 'showTip',
                        seriesIndex: 0,
                        dataIndex: params.dataIndex
                    });
                    
                    setTimeout(() => { isSyncingPointer = false; }, 0);
                }
            } else {
                // 如果没有 dataIndex，尝试从鼠标位置计算
                try {
                    const pointInPixel = [params.offsetX || 0, params.offsetY || 0];
                    if (pointInPixel[0] > 0 && pointInPixel[1] > 0) {
                        const pointInGrid = kdjChart.convertFromPixel({xAxisIndex: 0}, pointInPixel);
                        if (pointInGrid && pointInGrid.length > 0) {
                            const xValue = pointInGrid[0];
                            const dataIndex = Math.round(xValue);
                            
                            if (dataIndex >= 0 && dataIndex < stockData.length && dataIndex !== lastSyncIndex) {
                                isSyncingPointer = true;
                                lastSyncIndex = dataIndex;
                                
                                klineChart.dispatchAction({
                                    type: 'showTip',
                                    seriesIndex: 0,
                                    dataIndex: dataIndex
                                });
                                
                                volumeChart.dispatchAction({
                                    type: 'showTip',
                                    seriesIndex: 0,
                                    dataIndex: dataIndex
                                });
                                
                                setTimeout(() => { isSyncingPointer = false; }, 0);
                            }
                        }
                    }
                } catch (err) {
                    // 忽略转换错误
                }
            }
        });
        
        kdjChart.on('mouseout', function() {
            if (!isSyncingPointer) {
                lastSyncIndex = -1;
                klineChart.dispatchAction({
                    type: 'hideTip'
                });
                volumeChart.dispatchAction({
                    type: 'hideTip'
                });
            }
        });
    }
    

    // 窗口自适应
    window.addEventListener('resize', function() {
        if (klineChart) klineChart.resize();
        if (volumeChart) volumeChart.resize();
        if (kdjChart) kdjChart.resize();
    });
}

// 股票代码加载处理
function setupStockSelector() {
    const loadBtn = document.getElementById('loadBtn');
    const refreshBtn = document.getElementById('refreshBtn');
    const stockCodeInput = document.getElementById('stockCode');
    const statusMsg = document.getElementById('statusMsg');
    
    function loadStock() {
        const code = stockCodeInput.value.trim();
        if (!code) {
            alert('请输入股票代码');
            return;
        }
        // 移除可能的 sh/sz 前缀
        const cleanCode = code.replace(/^(sh|sz)/i, '');
        if (cleanCode.length !== 6) {
            alert('股票代码应为6位数字');
            return;
        }
        currentStockCode = cleanCode;
        initCharts(cleanCode);
    }
    
    // 刷新价格数据
    async function refreshPrices() {
        if (refreshBtn.disabled) return;
        
        refreshBtn.disabled = true;
        refreshBtn.textContent = '刷新中...';
        statusMsg.textContent = '正在刷新价格数据，请稍候...';
        statusMsg.className = 'status-msg';
        
        try {
            const response = await fetch('/api/refresh', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json'
                }
            });
            
            if (!response.ok) {
                throw new Error(`HTTP错误: ${response.status}`);
            }
            
            const result = await response.json();
            
            if (result.error) {
                throw new Error(result.error);
            }
            
            // 显示刷新结果
            const msg = `刷新完成：成功 ${result.ok}/${result.total}，失败 ${result.fail}`;
            statusMsg.textContent = msg;
            statusMsg.className = 'status-msg success';
            
            // 如果有错误，显示前几个
            if (result.errors && result.errors.length > 0) {
                console.warn('刷新错误:', result.errors);
            }
            
            // 如果当前有显示的股票，重新加载以显示最新数据
            if (currentStockCode) {
                setTimeout(() => {
                    initCharts(currentStockCode);
                }, 500);
            }
        } catch (error) {
            statusMsg.textContent = `刷新失败: ${error.message}`;
            statusMsg.className = 'status-msg error';
            console.error('刷新价格数据失败:', error);
        } finally {
            refreshBtn.disabled = false;
            refreshBtn.textContent = '刷新价格数据';
        }
    }
    
    loadBtn.addEventListener('click', loadStock);
    refreshBtn.addEventListener('click', refreshPrices);
    stockCodeInput.addEventListener('keypress', function(e) {
        if (e.key === 'Enter') {
            loadStock();
        }
    });
}

// 策略选股：展开/折叠、点击策略筛选、点击代码加载 K 线
function setupStrategyScreener() {
    const sectionHeader = document.getElementById('strategySectionHeader');
    const sectionBody = document.getElementById('strategySectionBody');
    const strategyList = document.getElementById('strategyList');
    const stockCodeList = document.getElementById('stockCodeList');
    const screenResultLoading = document.getElementById('screenResultLoading');
    const stockCodeInput = document.getElementById('stockCode');
    const screenerWindowInput = document.getElementById('screenerWindow');
    const buyPointDaysInput = document.getElementById('buyPointDays');

    if (!sectionHeader || !sectionBody) return;

    // 展开/折叠策略区域
    sectionHeader.addEventListener('click', function() {
        sectionBody.classList.toggle('collapsed');
    });

    // 读取设置：扫描窗口（默认60）、买点时间（默认3）
    function getScreenerParams() {
        var windowDays = 60;
        var buyPointDays = 3;
        if (screenerWindowInput && screenerWindowInput.value !== '') {
            var w = parseInt(screenerWindowInput.value, 10);
            if (!isNaN(w) && w > 0) windowDays = w;
        }
        if (buyPointDaysInput && buyPointDaysInput.value !== '') {
            var b = parseInt(buyPointDaysInput.value, 10);
            if (!isNaN(b) && b > 0) buyPointDays = b;
        }
        return { window: windowDays, buy_point_days: buyPointDays };
    }

    // 策略与 API 对应（当前仅 b1 使用全量选股接口，带设置参数）
    const strategyApi = {
        b1: function() {
            var p = getScreenerParams();
            var q = '?window=' + encodeURIComponent(p.window) + '&buy_point_days=' + encodeURIComponent(p.buy_point_days);
            return fetch('/api/screen' + q).then(function(r) { return r.json(); });
        }
    };

    // 点击策略项：执行选股并展示股票代码列表
    strategyList.addEventListener('click', async function(e) {
        const item = e.target.closest('.strategy-item');
        if (!item) return;
        const strategyId = item.getAttribute('data-strategy');
        const runScreen = strategyApi[strategyId];
        if (!runScreen) return;

        stockCodeList.innerHTML = '';
        screenResultLoading.style.display = 'block';

        try {
            const result = await runScreen();
            screenResultLoading.style.display = 'none';
            if (!result.success || !result.results) {
                return;
            }
            screenerResultsByCode = {};
            result.results.forEach(function(r) {
                screenerResultsByCode[r.code] = r;
                const code = r.code;
                const li = document.createElement('li');
                li.className = 'stock-code-item';
                li.textContent = getStockLabel(code);
                li.setAttribute('data-code', code);
                stockCodeList.appendChild(li);
            });
        } catch (err) {
            screenResultLoading.style.display = 'none';
            console.error('选股失败:', err);
        }
    });

    // 点击选股结果中的股票代码：在 K 线图中展示该股票并标注买点
    stockCodeList.addEventListener('click', function(e) {
        const item = e.target.closest('.stock-code-item');
        if (!item) return;
        const code = item.getAttribute('data-code');
        if (!code) return;
        currentStockCode = code;
        if (stockCodeInput) stockCodeInput.value = code;
        var analysis = screenerResultsByCode[code];
        var buyPointSignals = (analysis && analysis.buy_point_signals) ? analysis.buy_point_signals : [];
        initCharts(code, { buyPointSignals: buyPointSignals });
    });
}

// 页面加载完成后初始化：先拉取股票简称再初始化图表
document.addEventListener('DOMContentLoaded', async function() {
    setupStockSelector();
    setupStrategyScreener();
    try {
        var res = await fetch('/api/stocks');
        var data = await res.json();
        if (data.names && typeof data.names === 'object') {
            stockNames = data.names;
        }
    } catch (e) {
        console.warn('获取股票简称失败', e);
    }
    initCharts('000001');
});