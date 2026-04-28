# GOGOGO Player (Go + GPU/UI)

一个酷炫、简约风格的音乐播放器，使用 **Go + Ebiten(GPU UI)** 技术栈实现。

## 特性

- 深色极简面板设计
- 播放/暂停、重播、音量控制
- 动态可视化频谱条（GPU 渲染）
- 支持 `.mp3` / `.wav` 文件
- 未传入文件时自动播放内置 demo 音频

## 运行

```bash
go mod tidy
go run .
```

加载本地音乐文件：

```bash
go run . /path/to/song.mp3
```

## 操作

- `Space`: 播放/暂停
- `R`: 重播
- `↑/↓`: 音量增减
