package main

import (
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "net/url"
    // "strings"
    "regexp"
)

// DouyinVideoInfo 定义抖音视频信息的结构体
type DouyinVideoInfo struct {
    Code int    `json:"code"`
    Msg  string `json:"msg"`
    Data struct {
        Title    string `json:"title"`
        Author   string `json:"author"`
        VideoURL string `json:"url"` // 无水印视频地址
        CoverURL string `json:"cover"` // 封面图
        MusicURL string `json:"music_url"` // 背景音乐
    } `json:"data"`
}

// ParseDouyinLink 核心解析函数
func ParseDouyinLink(shareText string) (*DouyinVideoInfo, error) {
    // 1. 从用户消息中提取出干净的抖音短链接
    rawLink := extractDouyinURL(shareText)
    if rawLink == "" {
        return nil, fmt.Errorf("未在消息中发现抖音链接")
    }

    // 2. 构建请求URL (使用你提供的API)
    apiBase := "https://apicx.asia/api/douyin_parser"
    token := "ac55Gl82KD3D7Q0FKQc-Dw" // 注意：将token硬编码在代码中有安全风险，建议放入config.yaml

    // 对原始链接进行URL编码
    encodedLink := url.QueryEscape(rawLink)
    requestURL := fmt.Sprintf("%s?url=%s&token=%s", apiBase, encodedLink, token)

    // 3. 发送HTTP GET请求
    resp, err := http.Get(requestURL)
    if err != nil {
        return nil, fmt.Errorf("请求解析API失败: %v", err)
    }
    defer resp.Body.Close()

    // 4. 读取响应
    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return nil, fmt.Errorf("读取API响应失败: %v", err)
    }

    // 5. 解析JSON
    var videoInfo DouyinVideoInfo
    if err := json.Unmarshal(body, &videoInfo); err != nil {
        return nil, fmt.Errorf("解析API返回的JSON数据失败: %v", err)
    }

    // 6. 检查API是否返回成功
    if videoInfo.Code != 200 {
        return nil, fmt.Errorf("API返回错误: %s", videoInfo.Msg)
    }

    // 7. 返回解析成功的数据
    return &videoInfo, nil
}

// extractDouyinURL 从复杂文本中提取抖音短链接（增强版）
func extractDouyinURL(text string) string {
    // 正则表达式：匹配抖音标准分享短链
    // 解释：匹配以 http:// 或 https:// 开头（可选），然后是 v.douyin.com/，后面跟着至少一个字母、数字、下划线或减号（即视频ID部分）
    pattern := `https?://v\.douyin\.com/[A-Za-z0-9_-]+/?`
    re := regexp.MustCompile(pattern)

    match := re.FindString(text)
    // 如果没有匹配到 http(s):// 开头的，尝试匹配没有协议头的（用户可能只复制了 v.douyin.com/...）
    if match == "" {
        pattern = `v\.douyin\.com/[A-Za-z0-9_-]+/?`
        re = regexp.MustCompile(pattern)
        match = re.FindString(text)
        // 如果匹配到，补上 https:// 协议头，因为API通常需要完整URL
        if match != "" {
            match = "https://" + match
        }
    }

    // 可选：打印调试信息，确认提取结果
    fmt.Printf("【抖音调试】从文本中提取链接：输入=%s, 输出=%s\n", text, match)

    return match
}