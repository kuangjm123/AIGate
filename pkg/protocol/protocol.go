// Package protocol 定义网关对外和对内共享的协议标识、能力矩阵和模型引用格式。
// 本包不依赖任何供应商 SDK，也不依赖 internal 包。
package protocol

type Protocol string

const (
	AnthropicMessages Protocol = "anthropic_messages"
	OpenAIChat        Protocol = "openai_chat"
	OpenAIResponses   Protocol = "openai_responses"
	GeminiGenerate    Protocol = "gemini_generate"
)

func (p Protocol) Valid() bool {
	switch p {
	case AnthropicMessages, OpenAIChat, OpenAIResponses, GeminiGenerate:
		return true
	}
	return false
}
