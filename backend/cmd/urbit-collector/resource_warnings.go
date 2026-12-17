package main

import (
	"fmt"
	"git.thechristophgroup.org/thelifeandtimes/omabit/internal/protocol"
	"io"
)

func warnLoomMemory(w io.Writer, loom, memory uint8) {
	if loom >= 30 && loom <= 40 && uint64(1)<<(loom-30) > uint64(protocol.EffectiveMemoryGiB(memory)) {
		fmt.Fprintf(w, "Warning: loom reserves %d GiB of address space; container RAM is capped at %d GiB with no swap. A large checkpoint may need more RAM, especially for pack/meld.\n", uint64(1)<<(loom-30), protocol.EffectiveMemoryGiB(memory))
	}
}
