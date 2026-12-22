package term

import "syscall"

const getAttributes, setAttributes = syscall.TIOCGETA, syscall.TIOCSETA
