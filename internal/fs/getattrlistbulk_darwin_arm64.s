#include "textflag.h"

// The trampoline jumps to libSystem's getattrlistbulk; its address is what
// syscall.syscall6 calls.
TEXT getattrlistbulk_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_getattrlistbulk(SB)

GLOBL	·getattrlistbulkTrampolineAddr(SB), RODATA, $8
DATA	·getattrlistbulkTrampolineAddr(SB)/8, $getattrlistbulk_trampoline<>(SB)
