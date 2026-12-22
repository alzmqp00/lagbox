package diagnose

// Often several things are wrong at once. The one with the highest weight becomes the answer,
// and the others are mentioned below it. This is the whole order in one place.
//
// From 1 on, somebody has to wait for sure. Some causes weigh more the worse they are, so
// that the range below shows how far they can go.
const (
	weighFailing   = 5 // the disk may die today, and nothing is as urgent as that
	weighMemory    = 2 // to 4: it also keeps the disk busy, which would be the wrong answer
	weighKilled    = 1.95
	weighPromised  = 1.9 // the next program that needs memory crashes
	weighNoRoom    = 1.7 // no program can save anything
	weighSlowed    = 1.5 // to 2.2: a slow processor is full sooner, so this explains that too
	weighBlocked   = 1.4
	weighHost      = 1.3  // to 2.3
	weighPorts     = 1.25 // nothing new can connect, which has nothing to do with the rest
	weighCrowd     = 1.2
	weighDriver    = 1.1
	weighProgram   = 1.0 // to 2, by the part of the work that is its own
	weighDisk      = 1.0 // to 2, by the time that a request takes
	weighFrozen    = 1.0
	weighTraffic   = 0.95
	weighHotCard   = 0.92
	weighCardSpace = 0.9
	weighMoment    = 0.8 // a standstill in the record, where nothing else is said about it
	weighCard      = 0.7 // a game that uses the whole card is healthy

	// From here on others hardly have to wait, or it is only a hint.
	weighScan         = 0.65
	weighPowerLimit   = 0.62
	weighMildProgram  = 0.6 // also for many programs together
	weighMildTraffic  = 0.59
	weighLittleMemory = 0.58
	weighMuchPromised = 0.57
	weighNoTurbo      = 0.57 // the program that keeps the processor so busy is the better answer
	weighLittleRoom   = 0.56
	weighMildDisk     = 0.55
	weighNetwork      = 0.54
	weighMildHost     = 0.53
	weighMildScan     = 0.52
	weighOneCore      = 0.5
	weighFewChecks    = 0.48 // while another program is stuck on one core
	weighStutter      = 0.45 // what goes on all the time matters more than one moment
)
