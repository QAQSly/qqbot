package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/tencent-connect/botgo/dto"
	"github.com/tencent-connect/botgo/openapi"
)

// Processor is a struct to process message
type Processor struct {
	api openapi.OpenAPI
}

type RawString []byte

func (r RawString) MarshalJSON() ([]byte, error) {
    // 直接返回字符串，不进行Base64编码
    return []byte(`"` + string(r) + `"`), nil
}

// 创建一个自定义结构实现 APIMessage 接口
type CustomRichMediaMessage struct {
    MsgID    string                 `json:"msg_id,omitempty"`
    MsgType  int                    `json:"msg_type,omitempty"`
    Content  string                 `json:"content,omitempty"`
    Media    map[string]interface{} `json:"media,omitempty"`
    Timestamp int64                 `json:"timestamp,omitempty"`
}

func (m *CustomRichMediaMessage) GetEventID() string {
    return m.MsgID
}

func (m *CustomRichMediaMessage) GetSendType() dto.SendType {
    return dto.RichMedia // 返回 2
}

func containsDouyinLink(text string) bool {
    return strings.Contains(text, "v.douyin.com")
}

// ProcessChannelMessage is a function to process message
func (p Processor) ProcessChannelMessage(input string, data *dto.WSATMessageData) error {
	msg := generateDemoMessage(input, dto.Message(*data))
	if err := p.sendChannelReply(context.Background(), data.ChannelID, msg); err != nil {
		_ = p.sendChannelReply(context.Background(), data.GroupID, genErrMessage(dto.Message(*data), err))
	}
	return nil
}

// ProcessInlineSearch is a function to process inline search
func (p Processor) ProcessInlineSearch(interaction *dto.WSInteractionData) error {
	if interaction.Data.Type != dto.InteractionDataTypeChatSearch {
		return fmt.Errorf("interaction data type not chat search")
	}
	search := &dto.SearchInputResolved{}
	if err := json.Unmarshal(interaction.Data.Resolved, search); err != nil {
		log.Println(err)
		return err
	}
	if search.Keyword != "test" {
		return fmt.Errorf("resolved search key not allowed")
	}
	searchRsp := &dto.SearchRsp{
		Layouts: []dto.SearchLayout{
			{
				LayoutType: 0,
				ActionType: 0,
				Title:      "内联搜索",
				Records: []dto.SearchRecord{
					{
						Cover: "https://pub.idqqimg.com/pc/misc/files/20211208/311cfc87ce394c62b7c9f0508658cf25.png",
						Title: "内联搜索标题",
						Tips:  "内联搜索 tips",
						URL:   "https://www.qq.com",
					},
				},
			},
		},
	}
	body, _ := json.Marshal(searchRsp)
	if err := p.api.PutInteraction(context.Background(), interaction.ID, string(body)); err != nil {
		log.Println("api call putInteractionInlineSearch  error: ", err)
		return err
	}
	return nil
}

func genErrMessage(data dto.Message, err error) *dto.MessageToCreate {
	return &dto.MessageToCreate{
		Timestamp: time.Now().UnixMilli(),
		Content:   fmt.Sprintf("处理异常:%v", err),
		MessageReference: &dto.MessageReference{
			// 引用这条消息
			MessageID:             data.ID,
			IgnoreGetMessageError: true,
		},
		MsgID: data.ID,
	}
}

// ProcessGroupMessage 回复群消息
func (p Processor) ProcessGroupMessage(input string, data *dto.WSGroupATMessageData) error {
    log.Printf("【调试】收到群消息，开始处理。群：%s， 用户：%s， 内容：%s", data.GroupID, data.Author.Username, input)
    // =================douyin 解析=========================
     if containsDouyinLink(input) {
        videoInfo, err := ParseDouyinLink(input)
        if err != nil {
            // 解析失败，发送错误提示
            log.Printf("解析抖音链接失败: %v", err)
            errMsg := &dto.MessageToCreate{
                Content:   fmt.Sprintf("解析抖音链接失败: %v", err),
                MsgID:     data.ID,
                Timestamp: time.Now().UnixMilli(),
            }
            // 发送错误信息
            return p.sendGroupReply(context.Background(), data.GroupID, errMsg)
        }

        // 解析成功，构造并发送视频信息
        // replyContent := fmt.Sprintf(
        //     "解析到抖音视频：\n🎬 标题：%s\n👤 作者：%s\n",
        //     videoInfo.Data.Title,
        //     videoInfo.Data.Author,
        //     // videoInfo.Data.VideoURL,
        // )
        baseURL := "https://api.sgroup.qq.com" // QQ开放平台API基础地址，请确认无误
        fullURL := baseURL + "/v2/groups/" + data.GroupID + "/files"
        log.Printf("【上传调试】完整请求URL: %s", fullURL)
         uploadReq := map[string]interface{}{
            "file_type":      2, // 2代表视频
            "url":           videoInfo.Data.VideoURL, // 抖音MP4直链
            "srv_send_msg":  false, // 设为false，我们先获取file_info用于后续发送
        }
        // 使用 Transport 方法调用
        respData, err := p.api.Transport(
            context.Background(),
            "POST",
            fullURL,
            uploadReq,
        )
        if err != nil {
            log.Printf("调用上传文件接口失败: %v", err)
            return err
        }

        // 解析上传接口响应
        var uploadResp struct {
            FileUUID string `json:"file_uuid"`
            FileInfo string `json:"file_info"` // 核心字段
            TTL      int    `json:"ttl"`
            ID       string `json:"id"`
        }
        if err := json.Unmarshal(respData, &uploadResp); err != nil {
            log.Printf("解析上传接口响应失败: %v", err)
            return err
        }
        log.Printf("文件上传成功，file_info: %s, 有效期剩余: %d秒", uploadResp.FileInfo, uploadResp.TTL)
        // replyMsg := &dto.MessageToCreate{
        //     Content:   replyContent,
        //     MsgID:     data.ID,
        //     Timestamp: time.Now().UnixMilli(),
        // }
         // ========== 3. 使用 file_info 发送富媒体群消息 ==========
        // 构造富媒体消息
        // msg := &dto.MessageToCreate{
        //     Media: &dto.MediaInfo{
        //     FileInfo: RawString(uploadResp.FileInfo), // 关键：file_info 转为字节切片
        // },
        //     MsgID:     data.ID,
        //     Content:   fmt.Sprintf("抖音视频：%s - %s", videoInfo.Data.Title, videoInfo.Data.Author), // 可选，同时发送文字
        //     Timesta
        //     mp: time.Now().UnixMilli(),
        // }
        // 使用自定义结构
customMsg := &CustomRichMediaMessage{
    MsgID:    data.ID,
    MsgType:  7,
    Content:  fmt.Sprintf("抖音视频：%s - %s", videoInfo.Data.Title, videoInfo.Data.Author),
    Timestamp: time.Now().UnixMilli(),
    Media: map[string]interface{}{
        "file_info": uploadResp.FileInfo,
    },
}


    // ... 其他字段

        // 关键：发送解析结果，并直接返回，不再执行后面的默认回复
        return p.sendGroupReply(context.Background(), data.GroupID, customMsg)
    }
    //============================================
	msg := generateDemoMessage(input, dto.Message(*data))
	if err := p.sendGroupReply(context.Background(), data.GroupID, msg); err != nil {
		_ = p.sendGroupReply(context.Background(), data.GroupID, genErrMessage(dto.Message(*data), err))
	}

	return nil
}

// ProcessC2CMessage 回复C2C消息
func (p Processor) ProcessC2CMessage(input string, data *dto.WSC2CMessageData) error {
	userID := ""
	if data.Author != nil && data.Author.ID != "" {
		userID = data.Author.ID
	}
	msg := generateDemoMessage(input, dto.Message(*data))
	if err := p.sendC2CReply(context.Background(), userID, msg); err != nil {
		_ = p.sendC2CReply(context.Background(), userID, genErrMessage(dto.Message(*data), err))
	}
	return nil
}

func generateDemoMessage(input string, data dto.Message) *dto.MessageToCreate {
	log.Printf("收到指令: %+v", input)
	msg := ""
	if len(input) > 0 {
		msg += "收到:" + input
	}
	for _, _v := range data.Attachments {
		msg += ",收到文件类型:" + _v.ContentType
	}
	return &dto.MessageToCreate{
		Timestamp: time.Now().UnixMilli(),
		Content:   msg,
		MessageReference: &dto.MessageReference{
			// 引用这条消息
			MessageID:             data.ID,
			IgnoreGetMessageError: true,
		},
		MsgID: data.ID,
	}
}

// ProcessFriend 处理 c2c 好友事件
func (p Processor) ProcessFriend(wsEventType string, data *dto.WSC2CFriendData) error {
	// 请注意，这里是主动推送添加好友事件，后续改为 event id 被动消息
	replyMsg := dto.MessageToCreate{
		Timestamp: time.Now().UnixMilli(),
		Content:   "",
	}
	var content string
	switch strings.ToLower(wsEventType) {
	case strings.ToLower(string(dto.EventC2CFriendAdd)):
		log.Println("添加好友")
		content = fmt.Sprintf("ID为 %s 的用户添加机器人为好友", data.OpenID)
	case strings.ToLower(string(dto.EventC2CFriendDel)):
		log.Println("删除好友")
	default:
		log.Println(wsEventType)
		return nil
	}
	replyMsg.Content = content
	_, err := p.api.PostC2CMessage(
		context.Background(),
		data.OpenID,
		replyMsg,
	)
	if err != nil {
		log.Println(err)
		return err
	}
	return nil
}
