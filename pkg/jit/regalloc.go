package jit

// PhysicalRegister represents a hardware CPU register.
type PhysicalRegister int

const (
	RegNone PhysicalRegister = iota
	// AMD64 Registers
	RegRAX
	RegRCX
	RegRDX
	RegRBX
	RegRSI
	RegRDI
	RegR8
	RegR9
	RegR10
	RegR11
	RegR12
	RegR13
	RegR14
	RegR15
	// ARM64 Registers
	RegX0
	RegX1
	RegX2
	RegX3
	RegX4
	RegX5
	RegX6
	RegX7
	RegX8
	RegX9
	RegX10
	RegX11
	RegX12
	RegX13
	RegX14
	RegX15
)

// RegisterAllocation maps virtual IR registers to physical registers or stack spill slots.
type RegisterAllocation struct {
	VirtualToPhysical map[int]PhysicalRegister
	SpillSlots        map[int]int
	TotalSpillSlots   int
}

// AllocateRegisters performs register allocation on an IR function.
func AllocateRegisters(ir *IRFunction, availableRegs []PhysicalRegister) *RegisterAllocation {
	alloc := &RegisterAllocation{
		VirtualToPhysical: make(map[int]PhysicalRegister),
		SpillSlots:        make(map[int]int),
	}

	if len(availableRegs) == 0 {
		availableRegs = []PhysicalRegister{
			RegRAX, RegRBX, RegRCX, RegRDI, RegRSI, RegRDX,
			RegR8, RegR9, RegR10, RegR11,
		}
	}

	// Pre-map function parameters (locals 0..numInputs-1) to ABI registers
	numInputs := ir.NumParams
	if numInputs == 0 {
		numInputs = ir.NumLocals
	}
	usedPhysical := make(map[PhysicalRegister]bool)
	for i := 0; i < numInputs && i < len(availableRegs); i++ {
		alloc.VirtualToPhysical[i] = availableRegs[i]
		usedPhysical[availableRegs[i]] = true
	}

	// Build pool of available registers for virtual temporaries
	var tempPool []PhysicalRegister
	for _, reg := range availableRegs {
		if !usedPhysical[reg] {
			tempPool = append(tempPool, reg)
		}
	}
	if len(tempPool) == 0 {
		tempPool = availableRegs
	}

	regPoolIdx := 0
	spillCounter := 0

	// Scan through all instructions to allocate registers
	for _, bb := range ir.Blocks {
		for _, inst := range bb.Instructions {
			// Allocate for destination register if not already allocated
			if inst.Dst >= 0 {
				if _, exists := alloc.VirtualToPhysical[inst.Dst]; !exists {
					if _, spilled := alloc.SpillSlots[inst.Dst]; !spilled {
						if regPoolIdx < len(tempPool) {
							alloc.VirtualToPhysical[inst.Dst] = tempPool[regPoolIdx]
							regPoolIdx++
						} else {
							// Spill to stack
							alloc.SpillSlots[inst.Dst] = spillCounter
							spillCounter++
						}
					}
				}
			}
		}
	}

	alloc.TotalSpillSlots = spillCounter
	return alloc
}
