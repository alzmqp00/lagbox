# lagbox

[English](README.md) · **繁體中文**

**電腦突然卡住，等你打開工作管理員，一切又恢復正常了。**

lagbox 會記住剛才發生的事。它用一句話告訴你電腦為什麼變慢、是哪個程式造成的，以及你可以怎麼處理。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window.zh-TW-dark.png">
  <img src="docs/window.zh-TW.png" width="847" alt="lagbox 的視窗。最上方寫著：當時記憶體不足，Node.js 需要 14 GB 的記憶體，這台電腦共有 16 GB。下方是最近一小時處理器、記憶體與磁碟的使用情況，變慢的時段有標示，再下方是狀況清單。">
</picture>

<sub>圖中是 Windows 版。畫面上的一天是虛構的，但每個狀況的數值都是刻意重現相同情況時量到的。</sub>

- **容易上手**：只有一個檔案，不必安裝。
- **保護隱私**：從不使用網路，紀錄只留在你的電腦上。
- **不會弄壞電腦**：不更改任何設定，不關閉任何程式，也不需要系統管理員權限。
- **免費且開放原始碼**：支援 Windows、macOS 與 Linux，介面有九種語言。

[下載](#下載) ·
[可以分辨哪些原因](docs/causes.md)（英文） ·
[它會對電腦做什麼](SECURITY.md)（英文）

## 它會怎麼告訴你

工作管理員只列出數字，lagbox 會告訴你這些數字代表什麼。以下都是真實的回答，每次變慢都是為了測試而刻意造成的。

複製一個有數千個小檔案的資料夾，速度很慢，但處理器還有一半閒著：

> **Windows 防毒正在檢查 cp 使用的檔案。** 檢查工作占用了 7 個核心（共 16 個），程式開啟檔案時必須等待檢查完成。

八個執行緒同時搬移大量資料。工作管理員顯示處理器使用率 62%，其他數字都看不出異常：

> **記憶體的速度跟不上程式的需求。** 目前從記憶體讀取資料所需的時間約為平常的 4 倍。

有時候問題不在電腦，lagbox 也會直接說：

> **這台電腦目前沒有任何部分超出負荷。** 若仍覺得緩慢，原因可能是網路或程式本身，這些項目目前無法檢查。

## 下載

**Windows**：[下載 lagbox](https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe)，然後按兩下檔案。程式沒有數位簽章，所以第一次開啟時 Windows 可能會顯示警告。你可以先[檢查檔案](docs/verify.md)（英文）再開啟。

<details>
<summary><b>macOS 與 Linux</b></summary>

以下是 Apple 處理器的 Mac 使用的指令：

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

其他電腦請更換網址最後的檔名：

| 系統 | 檔案 |
|---|---|
| macOS（Apple 處理器） | `lagbox-darwin-arm64` |
| macOS（Intel 處理器） | `lagbox-darwin-amd64` |
| Linux | `lagbox-linux-amd64` |
| Linux（ARM） | `lagbox-linux-arm64` |

在 macOS 上，用瀏覽器下載的檔案會被封鎖，因為程式沒有簽章。[docs/verify.md](docs/verify.md)（英文）說明如何開啟。

</details>

<details>
<summary><b>Windows ARM 版、在終端機使用，或自行建置</b></summary>

所有檔案都在[下載頁](https://github.com/alzmqp00/lagbox/releases)，Windows ARM 版是 `lagbox-windows-arm64.exe`。

想在 Windows 的終端機使用，可以在下載時改成較短的檔名：

    curl.exe -L -o lagbox.exe https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe
    .\lagbox

把檔案移到 `PATH` 中的資料夾之後，在任何地方輸入 `lagbox` 都能執行。電腦上有 Go 1.27 以上的版本時，也可以自行建置：

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

</details>

**要移除 lagbox**，請刪除這個檔案，以及 `lagbox help` 最後一行列出的資料夾。

## 事後查原因

lagbox 只能說明它執行期間發生的事。在 Windows 上，只要讓視窗開著或縮到最小，它就會在時鐘旁邊持續記錄。電腦變慢時，圖表會標出那個時段，按一下就能看到原因。

它會保留最近 24 小時的紀錄，一天大約 3 MB，lagbox 本身使用約 30 MB 的記憶體。「檔案」選單中的「登入時啟動」會說明如何讓它每天自動執行。

## 在終端機使用

輸入 `lagbox`，大約四秒後就有答案。下圖是一台小型伺服器，Node.js 在建置時用光了記憶體：

<img src="docs/demo/lagbox.svg" width="800" alt="輸入 lagbox 之後，大約三秒就得到回答：電腦的記憶體不足，大部分是 Node.js 使用的。恢復正常之後，lagbox back 10m 會說明剛才發生了什麼事。">

    lagbox               立即檢查
    lagbox live          持續觀察，有圖表與變慢的清單
    lagbox record        持續記錄，按 Ctrl+C 結束
    lagbox back 10m      最近十分鐘發生的狀況
    lagbox at 14:32      該時間前後發生的狀況
    lagbox help          其他功能

## 它看不到什麼

- 網站或網路連線緩慢
- 電腦閒著，但程式本身執行緩慢
- 遊戲掉幀
- macOS 與 Linux：視窗沒有回應

[docs/causes.md](docs/causes.md)（英文）列出它在每個系統上可以分辨的原因。

## 它說得準嗎

測試時，腳本會刻意讓電腦變慢，lagbox 必須在不知情的情況下說出原因。在六種不同的系統上，54 題全部答對。不過這些都是明顯的情況，實際狀況可能更難分辨。過熱的部分也還沒有在真正過熱的筆電上測試過。[判斷方式](docs/how-it-works.md)（英文）說明做法，並列出每一項結果。

如果它說錯了，請[回報](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml)（可以用中文）。每個錯誤的答案都會變成一項測試。

## 常見問題

**為什麼不用工作管理員就好？** 工作管理員能顯示更詳細的即時資料，但你必須知道該看哪個數字，而且要在變慢的當下就打開它。如果你不清楚該看什麼，或當時沒有在看，就適合使用 lagbox。

**執行它安全嗎？** lagbox 沒有任何網路功能的程式碼，所以無法把資料傳出去。它只記錄程式名稱與數值，不記錄視窗標題、檔名或指令內容。它以 Go 撰寫，只使用標準函式庫，所以沒有其他需要信任的程式碼。[SECURITY.md](SECURITY.md)（英文）列出每一點對應的測試。

**它會拖慢電腦嗎？** 幾乎不會。它使用不到一個處理器核心的 1%。

## 參與開發

[CONTRIBUTING.md](CONTRIBUTING.md)（英文）說明測試方式，以及如何加入新的原因。

## 授權

[MIT](LICENSE)
