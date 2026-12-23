# lagbox：找出電腦變慢、卡頓的原因

[English](README.md) · **繁體中文**

電腦突然卡住，等你打開工作管理員，一切又恢復正常了。

lagbox 會在背景記下當時的狀況。電腦變慢、卡頓或當機過後，打開它就能看到是哪個程式造成的，以及可以怎麼處理。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window.zh-TW-dark.png">
  <img src="docs/window.zh-TW.png" width="847" alt="lagbox 的視窗。最上方寫著：當時記憶體不足，Node.js 需要 14 GB 的記憶體，這台電腦共有 16 GB。下方是最近一小時處理器、記憶體與磁碟的使用情況，變慢的時段有標示，再下方是狀況清單。">
</picture>

<sub>圖中使用示範資料。</sub>

## 下載

**Windows**：[下載 lagbox](https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe)，然後按兩下檔案。如果跳出藍色的警告視窗，請按「其他資訊」，再按「仍要執行」。

<details>
<summary><b>macOS 與 Linux</b></summary>

使用 Apple 處理器的 Mac，請把以下指令貼到終端機：

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

其他電腦請把網址裡的 `lagbox-darwin-arm64` 換成對應的檔名：

| 系統 | 檔案 |
|---|---|
| macOS（Intel 處理器） | `lagbox-darwin-amd64` |
| Linux | `lagbox-linux-amd64` |
| Linux（ARM） | `lagbox-linux-arm64` |

</details>

<details>
<summary><b>Windows ARM 版、自行建置與移除</b></summary>

所有檔案都在[下載頁](https://github.com/alzmqp00/lagbox/releases)，Windows ARM 版是 `lagbox-windows-arm64.exe`。[docs/verify.md](docs/verify.md)（英文）說明如何核對下載的檔案。

電腦上有 Go 1.27 以上的版本時，可以自行建置：

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

要移除 lagbox，請刪除這個檔案，以及 `lagbox help` 最後一行列出的資料夾。

</details>

## 怎麼用

打開 lagbox，它會先檢查電腦，幾秒後顯示結果。

接著把視窗縮到最小，它會在時鐘旁邊繼續記錄。電腦變慢時，圖表會用顏色標出那段時間：黃色是輕微，橘色是明顯，紅色是嚴重。點一下有顏色的地方，就能看到當時的原因。

紀錄會保留 24 小時。如果想每天自動執行，請看「檔案」選單裡的「登入時啟動」。

## 可以找出哪些原因

- **記憶體使用率過高**，以及是哪個程式用得最多。
- **CPU 使用率 100%**。就算是幾百個執行不到一秒的小程式造成的，也找得出來。
- **磁碟使用率 100%**、磁碟快滿了，或即將故障。
- **Windows 防毒**在你複製檔案或編譯程式時掃描檔案。
- **過熱降頻**，或處理器的用電達到上限。
- **程式沒有回應**。
- **顯示卡滿載**，或顯示卡的記憶體用完。
- **網路連接埠用完**，無法建立新的連線。

工作管理員裡有些名稱很難懂，lagbox 會直接說它是什麼：

| 工作管理員顯示的名稱 | 其實是 |
|---|---|
| Antimalware Service Executable、`MsMpEng.exe` | Windows 防毒 |
| `vmmem`、`vmmemWSL` | WSL，Docker 也會用到它 |
| `TiWorker.exe` | Windows Update |
| `SearchIndexer.exe` | Windows 搜尋 |
| `CompatTelRunner.exe` | Windows 遙測 |

例如，複製一個有數千個小檔案的資料夾時，它的回答是：

> **Windows 防毒正在檢查 cp 使用的檔案。** 檢查工作占用了 7 個核心（共 16 個），程式開啟檔案時必須等待檢查完成。

[完整清單](docs/causes.md)（英文）說明每個原因是怎麼判斷的。如果是網站或網路本身很慢，問題在電腦外面，lagbox 就找不到了。

## 在終端機使用

三個系統都能在終端機使用 `lagbox`。下圖是一台小型伺服器，Node.js 在建置時用光了記憶體：

<img src="docs/demo/lagbox.svg" width="800" alt="輸入 lagbox 之後，幾秒就得到回答：電腦的記憶體不足，大部分是 Node.js 使用的。恢復正常之後，lagbox back 10m 會說明剛才發生了什麼事。">

    lagbox               立即檢查
    lagbox live          持續觀察，有圖表與變慢的清單
    lagbox record        持續記錄，按 Ctrl+C 結束
    lagbox back 10m      最近十分鐘發生的狀況
    lagbox at 14:32      該時間前後發生的狀況
    lagbox help          其他功能

## 更多資訊

- [判斷方式與測試結果](docs/how-it-works.md)（英文）
- [讀取與儲存哪些資料](SECURITY.md)（英文）
- [回報判斷錯誤](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml)（可以用中文）
- [參與開發](CONTRIBUTING.md)（英文）

lagbox 免費且開放原始碼，採用 [MIT 授權](LICENSE)。介面有九種語言，可以在「語言」選單切換。
