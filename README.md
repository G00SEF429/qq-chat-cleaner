# QQ 聊天记录整理器

Windows 原生小工具，把从 QQ 复制出来的聊天记录整理成纯文本。用 Go 和 Unicode Win32 控件实现，运行不需要安装 Python、Go 或 .NET。整理过程不联网，不登录 QQ，不上传聊天内容。

## 使用

解压后双击 `QQChatCleaner.exe`。粘贴聊天记录，或者打开 TXT；勾选需要的选项，点「整理预览」，再复制或另存为 TXT。支持 UTF-8、带 BOM 的 UTF-16 和 GB18030，输出保存为 UTF-8。支持的 TXT 文件大小上限为 8 MiB。不覆盖通过本应用打开的原文件。

仓库的 **Actions → Windows build** 成功运行后，从该次构建的 **Artifacts** 下载 Windows x64 EXE（GitHub 要求登录才能下载工作流产物）。

### 输入格式（虚构示例）

```text
甲: 11-23 18:01:55
第一条
甲: 2024-11-23 18:02:00
第二条
乙：11-23 18:03:00
回复
```

默认输出：

```text
甲: 第一条；第二条
乙: 回复
```

可选择不合并相邻同一发言人，或去除第一条消息之前的备注。「去除图片标签」默认开启，只清除输出文本里的 HTML 图片标签，保留同一行的聊天文字；取消勾选可保留标签。不会打开、移动或删除实际图片。不会读取 QQ 专有数据库或导出附件。

## 开发

需要 Go 1.26.11 或更新版本；没有第三方模块。

```powershell
go test -v ./...
go vet ./...
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o QQChatCleaner.exe .
$p = Start-Process .\QQChatCleaner.exe -ArgumentList --smoke-test -PassThru -Wait
$p.ExitCode
```

在其他操作系统可运行解析测试，也可设置 `GOOS=windows` 和 `GOARCH=amd64` 交叉编译；界面冒烟测试需在 Windows 或兼容运行环境中执行。

若下载来源未经你的确认，不要运行陌生 EXE。本项目生成的文件未做 Windows 代码签名；也可以从源码自行构建。
