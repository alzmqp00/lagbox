package term

import "syscall"

const getAttributes, setAttributes = syscall.TCGETS, syscall.TCSETS
