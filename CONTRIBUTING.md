# 参与 OmniPlay

谢谢你愿意来反馈和贡献。

## 提 issue

- 用「问题反馈」或「功能建议」表单，带 * 的项都要填；一个 issue 只写一件事。
- 提之前先搜已有 issue，已关闭的也要搜；旧问题复发请在原 issue 下回复。
- 应用版本在「设置 → 备份与关于」最上面一行；播放类问题请写 Windows 版本与显卡型号，报错原文直接复制成文字。

## 提 PR

- 新功能先开 issue 对齐再写代码；修 bug 可直接提 PR 并写明 `Fixes #编号`。
- 一个 PR 只做一件事；新代码要接进真正的调用方。
- OmniPlay 只做 Windows 桌面端与哔哩哔哩、YouTube、抖音、TikTok 四个平台，不接受新增平台/模式的 PR。
- 提交前本地跑过相关测试与 `GOOS=windows GOARCH=amd64 go vet`。
