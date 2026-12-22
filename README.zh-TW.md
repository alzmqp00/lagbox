# lagbox

lagbox 用一句話告訴您電腦為什麼變慢。只要讓它記錄最近 24 小時，事後也查得到原因。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/window.zh-TW-dark.png">
  <img src="docs/window.zh-TW.png" width="847" alt="lagbox 的視窗。最上方寫著：當時記憶體不足，Node.js 需要 14 GB 的記憶體，這台電腦共有 16 GB。下方是最近一小時處理器、記憶體與磁碟的使用情況，變慢的時段有標示，再下方是狀況清單。">
</picture>

<sub>Windows 版，畫面中的一天是虛構的，各個狀況的數值則是刻意重現相同情況時量到的。</sub>

- 支援 Windows、Linux 與 macOS，只有一個檔案，不必安裝，也不需要系統管理員權限。
- 不使用網路，也不會變更電腦上的任何設定。
- 介面有繁體中文、英文等九種語言，可在選單中切換。

[安裝](#安裝) ·
[可以分辨的原因](docs/causes.md)（英文） ·
[它會對電腦做什麼](SECURITY.md)（英文）

## 它會怎麼回答

工作管理員顯示的是數字。lagbox 會說明數字代表什麼、是哪個程式造成的，以及可以怎麼處理。
以下都是真實的回答，每次變慢都是刻意造成的。

複製一個有數千個小檔案的資料夾，處理器還有一半閒置：

> **Windows 防毒正在檢查 cp 使用的檔案。** 檢查工作占用了 7 個核心（共 16 個），
> 程式開啟檔案時必須等待檢查完成。

八個執行緒同時搬移記憶體中的資料。工作管理員顯示處理器使用率 62%，其他數字都看不出異常：

> **記憶體存取壅塞。** 從記憶體讀取資料所需的時間約為平常的 4 倍。

編譯大型專案。每個編譯程式的執行時間不到一秒，工作管理員幾乎看不到，lagbox 會推算它們合計的用量：

> **處理器滿載，主要由 Go 造成。** 它占用了 16 個核心中的 10 個，其他程式只需短暫等候，您可能不會察覺。

問題不在電腦的時候：

> **目前沒有任何資源超出負荷。** 若仍覺得緩慢，原因可能是網路或程式本身，這些項目目前無法檢查。

## 安裝

從[下載頁](https://github.com/alzmqp00/lagbox/releases)取得適合的檔案：

| 系統 | 檔案 |
|---|---|
| Windows | `lagbox-windows-amd64.exe` |
| Windows（ARM） | `lagbox-windows-arm64.exe` |
| Linux | `lagbox-linux-amd64`、`lagbox-linux-arm64` |
| macOS（Apple 處理器） | `lagbox-darwin-arm64` |
| macOS（Intel 處理器） | `lagbox-darwin-amd64` |

**Windows**：按兩下檔案即可開啟。程式沒有數位簽章，第一次執行時 Windows 可能會顯示警告。
若也想在終端機使用，下載時將檔名存成 `lagbox.exe`：

    curl.exe -L -o lagbox.exe https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-windows-amd64.exe
    .\lagbox

**Linux 與 macOS**（以 Apple 處理器的 Mac 為例）：

    curl -L -o lagbox https://github.com/alzmqp00/lagbox/releases/latest/download/lagbox-darwin-arm64
    chmod +x lagbox
    ./lagbox

在 macOS 上用瀏覽器下載的檔案會被封鎖，因為程式沒有簽章；[docs/verify.md](docs/verify.md)（英文）說明如何開啟。

將檔案移到 `PATH` 中的資料夾（例如 `/usr/local/bin`）之後，輸入 `lagbox` 就能執行。
電腦上有 Go 1.27 以上的版本時，也可以自行建置：

    go install github.com/alzmqp00/lagbox/cmd/lagbox@latest

[docs/verify.md](docs/verify.md)（英文）說明如何確認下載的檔案確實由這份原始碼建置。
要移除 lagbox，請刪除該檔案，以及 `lagbox help` 最後一行列出的資料夾。
若曾設定登入時啟動，`lagbox startup` 也會說明如何取消。

## 變慢之後

等工作管理員開啟，電腦往往已經恢復，所有數值都正常。因此 lagbox 可以持續記錄。

在 Windows 上，只要視窗開著，或最小化在通知區域，lagbox 就會記錄。圖表上會標示變慢的時段，
按一下就能看到當時的原因。嚴重變慢之後會顯示一則通知，可以關閉。
「檔案」選單中的「登入時啟動」會說明如何讓它每天自動執行。

記錄時使用不到一個處理器核心的 1%，記憶體約 20 MB，開啟視窗時約 30 MB。一天的紀錄約 3 MB，最多不會超過 20 MB。

## 終端機

`lagbox live` 顯示的內容與視窗相同，三個系統都能使用：

<img src="docs/live.svg" width="859" alt="終端機中的 lagbox live：上方是答案，中間是三條圖表與標示出的變慢時段，下方是狀況清單。">

    lagbox               立即檢查
    lagbox live          持續觀察，有圖表與狀況清單
    lagbox record        持續記錄，按 Ctrl+C 結束
    lagbox back 10m      最近十分鐘發生的狀況
    lagbox at 14:32      該時間前後發生的狀況
    lagbox forget        刪除紀錄
    lagbox startup       如何在登入時自動開始記錄
    lagbox events        Windows 事件記錄中的過熱、當機與磁碟錯誤
    lagbox help          其他功能，例如 JSON 輸出與切換語言

## 看不到的情況

- 網站或網路連線緩慢（資料在途中遺失，或 Windows 的網路連接埠用盡時除外）
- 電腦閒置，但程式本身執行緩慢
- 遊戲掉幀
- Linux 與 macOS：視窗沒有回應
- macOS：是哪個系統程式在忙、功耗上限，以及網路遺失的資料
- 在容器中執行時：容器以外的狀況

## 判斷方式

忙碌的電腦不一定緩慢。處理器滿載時，lagbox 每秒會執行兩次原本需要 10 毫秒的工作，測量實際花費的時間是平常的幾倍。
在 16 個執行緒的處理器上，14 個執行緒忙於編譯時只有 1.1 倍，使用者不會察覺；20 個執行緒時則是 6 倍。

判斷記憶體時，lagbox 會觀察程式是否必須停下來，等候資料從磁碟讀回。只看可用記憶體容易誤判：
在一台 8 GB 的電腦上，某個需要 10 GB 的程式讓所有工作幾乎停擺，Windows 卻仍顯示 13% 可用。

[docs/causes.md](docs/causes.md)（英文）列出所有原因、判斷依據，以及是否經過實測。

## 準確度

測試時，腳本會依隨機順序讓電腦變慢，lagbox 必須在不知情的情況下指出原因與程式。其中包含誤導用的情境，
例如只有一半的核心在忙（其實沒有問題），或某個程式在記憶體中搬移大量資料，同時另一個程式讓磁碟滿載。

| 電腦 | 答對題數 |
|---|---|
| Windows 11 桌上型電腦，日常使用中 | 10 題對 10 題 |
| Windows Server，2 個處理器、8 GB，包含記憶體用盡 | 7 題對 7 題 |
| Linux，2 個處理器，磁碟速度等同舊式硬碟 | 10 題對 10 題 |
| Linux，4 個處理器，平價 SSD | 10 題對 10 題 |
| Linux，沒有置換空間 | 10 題對 10 題 |
| macOS，包含記憶體用盡 | 7 題對 7 題 |

這些都是刻意造成的明顯情況，實際狀況可能較難分辨。過熱、功耗上限與供電不足目前只用虛構的數值測試過，
因為需要真正過熱的筆電。最初的版本只答對 8 題中的 4 題、6 題中的 3 題，每個錯誤的答案後來都成為一項測試。

每次修改程式之後，[GitHub 會在 Windows、Ubuntu 與 macOS 上執行測試](https://github.com/alzmqp00/lagbox/actions/workflows/test.yml)，
並保留完整輸出。

## 不會做的事

- **不使用網路。** 程式沒有匯入任何網路套件，並有測試確保這一點。
- **不變更電腦。** 不會關閉程式，也不會刪除自身紀錄以外的檔案。登入時自動啟動只提供說明，由您自行設定。
- **不要求系統管理員權限。**
- **不記錄隱私。** 紀錄只有程式名稱與數值，沒有指令內容、視窗標題或檔名，而且只保存在這台電腦。

lagbox 以 Go 撰寫，只使用標準函式庫，沒有其他需要信任的程式碼。[SECURITY.md](SECURITY.md)（英文）
列出每一點對應的程式碼或測試。

## 常見問題

**必須一直執行嗎？** 不必。執行 `lagbox` 四秒就能完成檢查。只有要查詢過去的狀況時，當時必須正在記錄。

**電腦睡眠或重新啟動之後呢？** 紀錄會接續下去。查詢的時間若沒有紀錄，lagbox 會直接說明。

**支援哪些版本？** Go 1.27 需要 [Windows 10 或 macOS 13 以上](https://go.dev/wiki/MinimumRequirements)。
已在 Windows 11（包含 ARM）、Windows Server 2022 與 2025、Ubuntu、Debian 13 及 macOS 26 上測試，尚未在 Windows 10 上測試。

**與其他工具有什麼不同？** 工作管理員、資源監視器、Process Explorer、htop 與 btop 能顯示當下更詳細的資料，
atop 與 sysstat 也會保留紀錄，但使用者必須知道該看哪個數字。lagbox 是給不清楚該看什麼，或變慢時沒有在看的人使用。

**判斷錯誤怎麼辦？** 請[回報](https://github.com/alzmqp00/lagbox/issues/new?template=wrong-answer.yml)（可使用中文）。
表單會說明需要提供哪些數值，內容包含電腦上較忙的程式名稱，送出前請先確認。

[CONTRIBUTING.md](CONTRIBUTING.md)（英文）說明測試方式，以及如何加入新的原因。

## 授權

[MIT](LICENSE)
