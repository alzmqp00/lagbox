package speak

// The words of the window.
func init() {
	add(&chinese)
	for english, other := range map[string]string{
		"&File": "檔案(&F)", "&Check now": "立即檢查(&C)", "Copy &report": "複製報告(&R)", "&Delete the record...": "刪除紀錄(&D)...", "E&xit": "結束(&X)",
		"Start at &login...": "登入時啟動(&L)...", "&Notify me after a severe slowdown": "嚴重變慢後通知我(&N)",
		"lagbox does not change your computer by itself. To let Windows start it when you log in:\n\n1. Press Windows+R, type shell:startup and press Enter. A folder opens.\n2. Hold the Alt key and drag %[1]s into that folder. This creates a shortcut.\n\nFrom the next login on, lagbox records next to the clock. To undo it, delete the shortcut.\n\n%[1]s is here and should stay here:\n%[2]s": "lagbox 不會自行變更您的電腦。若要在登入 Windows 時自動啟動：\n\n1. 按 Windows+R，輸入 shell:startup 後按 Enter，會開啟一個資料夾。\n2. 按住 Alt 鍵，將 %[1]s 拖曳到該資料夾，就會建立捷徑。\n\n從下次登入起，lagbox 會在通知區域自動記錄。如要取消，請刪除該捷徑。\n\n%[1]s 位於下列位置，之後請勿移動：\n%[2]s",
		"&View": "檢視(&V)", "Minimise to the notification &area": "最小化至通知區域(&A)",
		"&Language": "語言 (&Language)", "&System language": "系統語言(&S)",
		"&Help": "說明(&H)", "&About lagbox": "關於 lagbox(&A)", "&Open lagbox": "開啟 lagbox(&O)",
		"Last %d minutes": "最近 %d 分鐘", "Last hour": "最近 1 小時", "Last %d hours": "最近 %d 小時",

		"Current state": "目前狀態", "Current state, checked at %s": "目前狀態（%s 檢查）", "%s, duration %s": "%s，持續 %s",
		"Checking the computer...": "正在檢查電腦...", "This takes about four seconds.": "約需四秒。", "Also: %s": "另外：%s",
		"%.0f s": "%.0f 秒", "%.0f min": "%.0f 分鐘", "%.1f h": "%.1f 小時",

		"Processor": "處理器", "Memory": "記憶體", "Disk": "磁碟",
		"Recorded events": "狀況紀錄", "Measurements": "詳細數值", "Windows event log": "Windows 事件記錄",
		"Date and time": "日期和時間", "Duration": "持續時間", "Event": "狀況", "Program": "程式", "Impact": "影響",
		"A&ppearance": "外觀(&P)", "Like &Windows": "依照 Windows(&W)", "&Light": "淺色(&L)", "&Dark": "深色(&D)", "Period shown": "顯示期間",
		"Severe": "嚴重", "Noticeable": "明顯", "Slight": "輕微", "None": "無",
		"&Back to now": "返回目前狀態(&B)", "&Back to the current state": "返回目前狀態(&B)",
		"Current values": "目前數值", "Values at %s": "%s 的數值", "Average during this event": "該時段的平均值",
		"The graph fills while lagbox is running.": "lagbox 執行期間會逐漸填滿圖表。",
		"No slowdown has been recorded. Minimise the window to keep recording, and return after the next slowdown.": "尚未記錄到變慢的狀況。可將視窗最小化以繼續記錄，下次電腦變慢後再回來查看。",
		"Windows has recorded no overheating, crashes or disk errors in the last three months.":                     "過去三個月內，Windows 沒有記錄到過熱、當機或磁碟錯誤。",
		"lagbox is still recording": "lagbox 仍在記錄", "Click this icon to open the window again.": "按一下此圖示即可重新開啟視窗。",
		"Item": "項目", "Value": "數值", "Normal range": "正常範圍",
		"Last occurred": "最近發生時間", "Count": "次數", "Description": "說明",

		"Recording every 5 seconds. All data stays on this computer.":   "每 5 秒記錄一次，所有資料只保存在這台電腦。",
		"Another lagbox is recording. All data stays on this computer.": "另一個 lagbox 正在記錄，所有資料只保存在這台電腦。",
		"Not recorded: %s":                         "沒有紀錄的時段：%s",
		"%q is unknown; see lagbox help":           "無法辨識 %q，請參閱 lagbox help",
		"%q is not a time; try 14:32":              "%q 不是時間，請輸入如 14:32",
		"%q is not a time span; try 10m, 2h or 1d": "%q 不是時間長度，請輸入如 10m、2h 或 1d",
		"the recorder is running; stop it with Ctrl+C or close its window, then try again": "正在記錄中。請按 Ctrl+C 停止或關閉其視窗，再試一次。",
		"another lagbox is already recording":                                              "另一個 lagbox 正在記錄。",
		"Reading the event log of Windows...":                                              "正在讀取 Windows 事件記錄...",
		"The event log of Windows could not be read completely.":                           "無法完整讀取 Windows 事件記錄。",
		"Not recording":               "未記錄",
		"Record since %s":             "紀錄始於 %s",
		"The report has been copied.": "已複製報告。",
		"Delete everything that has been recorded so far? This cannot be undone.": "要刪除目前為止的所有紀錄嗎？此動作無法復原。",
		"The record is in use by another lagbox. Close that one first.":           "另一個 lagbox 正在使用紀錄，請先將它關閉。",
		"lagbox %s\n\nExplains why a computer is slow, also after the fact.\n\nIt does not use the network, changes nothing on the computer and needs no administrator rights. The record holds program names and numbers only.\n\nLicence: MIT\ngithub.com/alzmqp00/lagbox": "lagbox %s\n\n說明電腦變慢的原因，事後也能查詢。\n\n不使用網路、不變更電腦上的任何設定，也不需要系統管理員權限。紀錄只包含程式名稱與數值。\n\n授權條款：MIT\ngithub.com/alzmqp00/lagbox",

		"Processor load": "處理器使用率", "Processor speed (relative to nominal)": "處理器速度（相對於基本速度）", "Guaranteed processor performance": "處理器保證效能", "Processor power": "處理器功耗",
		"Long-term power limit": "長時間功耗上限", "Processor temperature": "處理器溫度", "Scheduling delay": "排程延遲", "Interrupts and drivers (busiest core)": "中斷與驅動程式（最忙的核心）",
		"Available memory": "可用記憶體", "Committed virtual memory": "已認可的虛擬記憶體", "Page file in use": "分頁檔使用量", "Pages read from disk": "從磁碟讀入的分頁", "Pages written to disk": "寫入磁碟的分頁",
		"Memory latency": "記憶體延遲", "Disk active time": "磁碟使用中時間", "Disk response time": "磁碟回應時間", "Disk transfer (read / write)": "磁碟傳輸（讀取 / 寫入）", "Disk temperature": "磁碟溫度",
		"Free space on the system disk": "系統磁碟可用空間", "Graphics load": "顯示卡使用率", "Graphics memory": "顯示卡記憶體", "Graphics temperature": "顯示卡溫度", "Packets sent again": "重新傳送的封包",

		// the live view in the terminal; these stand in one line at the bottom
		"Select": "選取", "Back": "返回", "Check": "檢查", "Period": "期間", "View": "檢視", "Quit": "結束",
		"No slowdown has been recorded. Keep lagbox running, and return after the next slowdown.": "尚未記錄到變慢的狀況。請讓 lagbox 繼續執行，下次電腦變慢後再回來查看。",
		"The terminal window is too small.": "終端機視窗太小。", "This command needs a terminal.": "此指令必須在終端機中執行。",

		"lagbox now answers in English.": "lagbox 之後會使用繁體中文。",
	} {
		chinese.words[english] = other
	}
}
