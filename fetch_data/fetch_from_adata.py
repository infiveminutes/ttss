import adata
from datetime import datetime, timedelta
from typing import Dict, Optional
import pandas as pd
import os
from pathlib import Path

# adata.proxy(is_proxy=True, ip='60.167.21.27:1133')


def get_all_stocks_price_data(n_days: int = 5, k_type: int = 1) -> Dict[str, pd.DataFrame]:
    """
    获取股市中所有股票最近n天的价格情况
    
    Args:
        n_days: 最近n天，默认为5天
        k_type: K线类型，1=日K，其他类型参考adata文档
    
    Returns:
        dict: key为股票代码，value为该股票的价格数据DataFrame
    """
    # 计算开始日期（从今天往前推n天）
    end_date = datetime.now()
    start_date = end_date - timedelta(days=n_days)
    start_date_str = start_date.strftime('%Y-%m-%d')
    
    # 获取所有股票代码
    all_codes_df = adata.stock.info.all_code()
    
    # 如果返回的是DataFrame，提取股票代码列
    if isinstance(all_codes_df, pd.DataFrame):
        # 通常股票代码列名为 'code' 或 'stock_code'，根据实际情况调整
        if 'code' in all_codes_df.columns:
            stock_codes = all_codes_df['code'].tolist()
        elif 'stock_code' in all_codes_df.columns:
            stock_codes = all_codes_df['stock_code'].tolist()
        else:
            # 如果没有找到，尝试第一列
            stock_codes = all_codes_df.iloc[:, 0].tolist()
    else:
        # 如果不是DataFrame，可能需要转换或处理
        stock_codes = all_codes_df if isinstance(all_codes_df, list) else []
    
    # 存储结果的字典
    result_dict = {}
    
    # 遍历每个股票代码，获取价格数据
    for stock_code in stock_codes:
        try:
            # 确保股票代码是字符串格式
            stock_code_str = str(stock_code).zfill(6)  # 确保是6位数字
            
            # 获取该股票的市场数据
            price_data = adata.stock.market.get_market(
                stock_code=stock_code_str,
                k_type=k_type,
                start_date=start_date_str
            )
            
            # 如果成功获取数据，添加到结果字典
            if price_data is not None and not price_data.empty:
                result_dict[stock_code_str] = price_data
            
            print(stock_code, price_data.head())

        except Exception as e:
            # 如果某个股票获取失败，跳过并继续
            print(f"获取股票 {stock_code} 数据失败: {e}")
            continue
    
    return result_dict


def save_stocks_data_to_files(
    stocks_data: Dict[str, pd.DataFrame],
    data_dir: str = "data/stocks",
    date_column: str = None
) -> None:
    """
    将股票数据保存到文件中，每只股票一个文件，自动追加新数据并去重
    
    Args:
        stocks_data: 股票数据字典，key为股票代码，value为DataFrame
        data_dir: 数据保存目录，默认为 "data/stocks"
        date_column: 日期列名，如果为None则自动检测（通常为 'date' 或 'trade_date'）
    """
    # 创建数据目录
    Path(data_dir).mkdir(parents=True, exist_ok=True)
    
    for stock_code, new_data in stocks_data.items():
        if new_data is None or new_data.empty:
            continue
            
        file_path = os.path.join(data_dir, f"{stock_code}.csv")
        
        # 自动检测日期列
        if date_column is None:
            # 常见的日期列名
            possible_date_cols = ['date', 'trade_date', '交易日期', 'Date', 'DATE']
            date_column = None
            for col in possible_date_cols:
                if col in new_data.columns:
                    date_column = col
                    break
            
            # 如果还是没找到，尝试第一列
            if date_column is None and len(new_data.columns) > 0:
                date_column = new_data.columns[0]
        
        if date_column is None:
            print(f"警告: 无法找到日期列，股票 {stock_code} 的数据可能无法正确去重")
            date_column = new_data.columns[0] if len(new_data.columns) > 0 else None
        
        # 如果文件已存在，读取现有数据并合并
        if os.path.exists(file_path):
            try:
                existing_data = pd.read_csv(file_path)
                
                # 确保日期列格式一致
                if date_column in existing_data.columns:
                    existing_data[date_column] = pd.to_datetime(existing_data[date_column])
                    new_data[date_column] = pd.to_datetime(new_data[date_column])
                    
                    # 合并数据，基于日期列去重（保留新数据）
                    combined_data = pd.concat([existing_data, new_data], ignore_index=True)
                    # 按日期去重，保留最后一条（即新数据优先）
                    combined_data = combined_data.drop_duplicates(
                        subset=[date_column],
                        keep='last'
                    )
                    # 按日期排序
                    combined_data = combined_data.sort_values(by=date_column)
                else:
                    # 如果没有日期列，直接追加
                    combined_data = pd.concat([existing_data, new_data], ignore_index=True)
                    combined_data = combined_data.drop_duplicates(keep='last')
                    
            except Exception as e:
                print(f"读取现有文件 {file_path} 失败: {e}，将创建新文件")
                combined_data = new_data
        else:
            combined_data = new_data
        
        # 保存到文件
        try:
            combined_data.to_csv(file_path, index=False, encoding='utf-8')
            print(f"已保存股票 {stock_code} 的数据到 {file_path} (共 {len(combined_data)} 条记录)")
        except Exception as e:
            print(f"保存股票 {stock_code} 数据失败: {e}")


def load_stock_data(
    stock_code: str,
    data_dir: str = "data/stocks"
) -> Optional[pd.DataFrame]:
    """
    从文件中加载指定股票的数据
    
    Args:
        stock_code: 股票代码（6位字符串）
        data_dir: 数据目录，默认为 "data/stocks"
    
    Returns:
        DataFrame或None（如果文件不存在）
    """
    file_path = os.path.join(data_dir, f"{stock_code}.csv")
    
    if not os.path.exists(file_path):
        return None
    
    try:
        return pd.read_csv(file_path)
    except Exception as e:
        print(f"读取股票 {stock_code} 数据失败: {e}")
        return None


def load_all_stocks_data(
    data_dir: str = "data/stocks"
) -> Dict[str, pd.DataFrame]:
    """
    从文件中加载所有股票的数据
    
    Args:
        data_dir: 数据目录，默认为 "data/stocks"
    
    Returns:
        字典，key为股票代码，value为DataFrame
    """
    result_dict = {}
    
    if not os.path.exists(data_dir):
        return result_dict
    
    # 遍历目录中的所有CSV文件
    for file_name in os.listdir(data_dir):
        if file_name.endswith('.csv'):
            stock_code = file_name.replace('.csv', '')
            data = load_stock_data(stock_code, data_dir)
            if data is not None:
                result_dict[stock_code] = data
    
    return result_dict


# 示例使用
if __name__ == "__main__":
    res_df = adata.stock.market.get_market(stock_code='000001', k_type=1, start_date='2021-01-01')
    print(res_df)

    # 获取最近5天的所有股票价格数据
    all_stocks_data = get_all_stocks_price_data(n_days=5)
    
    print(f"成功获取 {len(all_stocks_data)} 只股票的数据")
    
    # 保存数据到文件（自动追加并去重）
    save_stocks_data_to_files(all_stocks_data)
    
