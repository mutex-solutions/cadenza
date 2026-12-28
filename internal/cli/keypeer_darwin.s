#include "textflag.h"

// Where the calls of libproc.h are, for keypeer_darwin.go.

TEXT procListPids<>(SB),NOSPLIT,$0-0
	JMP	libc_proc_listpids(SB)
GLOBL	·procListPidsAddr(SB), RODATA, $8
DATA	·procListPidsAddr(SB)/8, $procListPids<>(SB)

TEXT procPidInfo<>(SB),NOSPLIT,$0-0
	JMP	libc_proc_pidinfo(SB)
GLOBL	·procPidInfoAddr(SB), RODATA, $8
DATA	·procPidInfoAddr(SB)/8, $procPidInfo<>(SB)

TEXT procPidFDInfo<>(SB),NOSPLIT,$0-0
	JMP	libc_proc_pidfdinfo(SB)
GLOBL	·procPidFDInfoAddr(SB), RODATA, $8
DATA	·procPidFDInfoAddr(SB)/8, $procPidFDInfo<>(SB)
