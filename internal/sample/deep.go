package sample

// What lies deeper than the numbers of a task manager. All of it is optional: zero,
// empty or nil means that the system did not tell. That way a record of an older
// lagbox, which does not have these fields, still says the truth.

// Deep is a part of every Snapshot.
type Deep struct {
	Power *Power `json:"power,omitempty"`
	Drive *Drive `json:"drive,omitempty"` // the busiest disk, or one that is failing
	Card  *Card  `json:"card,omitempty"`  // the graphics card with the most memory of its own

	Drivers float64 `json:"drivers,omitempty"` // 0 to 1, the time that one core spends on interrupts, for the core with the most
	Stolen  float64 `json:"stolen,omitempty"`  // 0 to 1, processor time that the host of this virtual machine gave to others
	Fetch   float64 `json:"fetch,omitempty"`   // nanoseconds until something arrives from memory, past all caches

	UsualFetch float64 `json:"usualFetch,omitempty"` // the shortest one since lagbox was started
	WriteSize  float64 `json:"writeSize,omitempty"`  // bytes per write to disk
	BestWrite  float64 `json:"bestWrite,omitempty"`  // the most bytes per second that went to disk in the last minutes while it was just as busy

	Killed      int     `json:"killed,omitempty"`      // programs that Linux has ended because no memory was left
	Thrash      float64 `json:"thrash,omitempty"`      // pages per second that had been thrown out of memory and were needed again
	CommitLimit uint64  `json:"commitLimit,omitempty"` // bytes that can be promised to programs, memory and page file together
	SwapSize    uint64  `json:"swapSize,omitempty"`    // bytes of the page file or swap space
	SwapUsed    uint64  `json:"swapUsed,omitempty"`
	Kernel      uint64  `json:"kernel,omitempty"`    // bytes that the kernel and its drivers hold and cannot give back
	Hidden      uint64  `json:"hidden,omitempty"`    // bytes that are installed but that the system cannot use
	Unwritten   uint64  `json:"unwritten,omitempty"` // bytes that programs have written and that wait for the disk

	SystemFree uint64 `json:"systemFree,omitempty"` // bytes free on the disk with the system
	SystemSize uint64 `json:"systemSize,omitempty"`
	FullDisk   string `json:"fullDisk,omitempty"` // where that is, when it is not the disk with the system: "/var"

	Sent    float64  `json:"sent,omitempty"`    // network packets per second
	Resent  float64  `json:"resent,omitempty"`  // 0 to 1, how many of them had to be sent again
	Ports   float64  `json:"ports,omitempty"`   // 0 to 1, how many of the ports for new connections are in use
	Blocked []string `json:"blocked,omitempty"` // programs that stood still all the time because a disk or a network drive did not answer
}

// AllPorts is how many ports Windows has for new connections, unless somebody has changed it.
const AllPorts = 16384

// Power is why the processor may be slower than it could be.
type Power struct {
	Limit    float64 `json:"limit,omitempty"`    // 0 to 1, the part of its speed that the firmware or the system allows
	Hot      float64 `json:"hot,omitempty"`      // 0 to 1, the time in which it was slowed down because of heat
	Starved  bool    `json:"starved,omitempty"`  // slowed down because the power supply cannot deliver enough current
	Heat     float64 `json:"heat,omitempty"`     // degrees Celsius of the hottest sensor. Many desktop computers report nonsense, so only a high value means something
	Watts    float64 `json:"watts,omitempty"`    // what the processor uses
	MaxWatts float64 `json:"maxWatts,omitempty"` // what it may use for more than a minute
	Best     float64 `json:"best,omitempty"`     // the highest Speed in the last minutes while it was just as busy
	Saving   string  `json:"saving,omitempty"`   // a setting that saves energy: "battery saver", "efficiency mode" or "power plan"
	Cap      float64 `json:"cap,omitempty"`      // 0 to 1, the part of its speed that the power plan allows, when that is not all of it
	Battery  bool    `json:"battery,omitempty"`  // it runs on its battery
	Draining bool    `json:"draining,omitempty"` // it is plugged in, and the battery gets emptier all the same
}

// Drive is what a disk says about itself.
type Drive struct {
	Spins   bool    `json:"spins,omitempty"`   // a hard disk with moving parts
	Heat    float64 `json:"heat,omitempty"`    // degrees Celsius
	TooHot  float64 `json:"tooHot,omitempty"`  // the temperature at which it warns
	Slowing bool    `json:"slowing,omitempty"` // it has slowed itself down because of heat since the last snapshot that knew
	Failing string  `json:"failing,omitempty"` // "failing", "read-only" or "worn out", in its own opinion
}

// Card is a graphics card with memory of its own.
type Card struct {
	Memory  uint64  `json:"memory,omitempty"`  // bytes
	Used    uint64  `json:"used,omitempty"`    // bytes
	Spilled uint64  `json:"spilled,omitempty"` // bytes that programs keep in the memory of the computer instead
	Heat    float64 `json:"heat,omitempty"`    // degrees Celsius
	TooHot  float64 `json:"tooHot,omitempty"`  // the temperature at which it slows down
	Resting bool    `json:"resting,omitempty"` // it does nothing, while a weaker graphics chip does all the work
}
