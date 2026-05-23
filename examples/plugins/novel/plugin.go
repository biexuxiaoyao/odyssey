package novel

import noveldomain "github.com/odyssey-ai/odyssey/internal/domain/novel"

// NewPlugin 委托给 internal/domain/novel 领域包
var NewPlugin = noveldomain.NewPlugin

// PluginID 委托给 internal/domain/novel 领域包
var PluginID = noveldomain.PluginID

// NewPluginWithConfig 委托给 internal/domain/novel
var NewPluginWithConfig = noveldomain.NewPluginWithConfig

// Config 委托给 internal/domain/novel
type Config = noveldomain.Config

// Plugin 委托给 internal/domain/novel
type Plugin = noveldomain.Plugin

// AllChapters 委托给 internal/domain/novel
var AllChapters = noveldomain.AllChapters

// BuildChapterPrompt 委托给 internal/domain/novel
var BuildChapterPrompt = noveldomain.BuildChapterPrompt

// NewClaudeCodeLLM 委托给 internal/domain/novel
var NewClaudeCodeLLM = noveldomain.NewClaudeCodeLLM

// TotalWords 委托给 internal/domain/novel
var TotalWords = noveldomain.TotalWords

// BatchCount 委托给 internal/domain/novel
var BatchCount = noveldomain.BatchCount

// ChapterValidator 委托给 internal/domain/novel
type ChapterValidator = noveldomain.ChapterValidator
