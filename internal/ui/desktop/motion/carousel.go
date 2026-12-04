package motion

type CarouselSlotRole uint8

const (
	SlotHidden CarouselSlotRole = iota
	SlotRearLeft
	SlotWingLeft
	SlotCenterHero
	SlotWingRight
	SlotRearRight
)

type CarouselSlotPose struct {
	Role    CarouselSlotRole
	RelStep int
	Scale   float32
	WidthPX float32
	OffsetX float32
	ZOrder  int
	Visible bool
}

// ComputeCarouselSlot resolves the D01 5-card Click-to-Center carousel pose
// for item index relative to activeIndex across a circular ring of total items.
func ComputeCarouselSlot(index, activeIndex, total int) CarouselSlotPose {
	if total <= 0 || index < 0 || index >= total {
		return CarouselSlotPose{}
	}
	active := ((activeIndex % total) + total) % total
	diff := index - active
	half := total / 2
	if diff > half {
		diff -= total
	} else if diff < -half {
		diff += total
	}
	if total%2 == 0 && diff == -half {
		diff = half
	}

	wingOffset := (CarouselCenterWidthPX*0.5 + CarouselWingWidthPX*0.5) - CarouselWingOverlapPX
	rearOffset := wingOffset + (CarouselWingWidthPX*0.5 + CarouselRearWidthPX*0.5) - CarouselRearOverlapPX

	switch diff {
	case 0:
		return CarouselSlotPose{
			Role: SlotCenterHero, RelStep: 0, Scale: CarouselCenterScale,
			WidthPX: CarouselCenterWidthPX, OffsetX: 0, ZOrder: 30, Visible: true,
		}
	case -1:
		return CarouselSlotPose{
			Role: SlotWingLeft, RelStep: -1, Scale: CarouselWingScale,
			WidthPX: CarouselWingWidthPX, OffsetX: -wingOffset, ZOrder: 20, Visible: true,
		}
	case 1:
		return CarouselSlotPose{
			Role: SlotWingRight, RelStep: 1, Scale: CarouselWingScale,
			WidthPX: CarouselWingWidthPX, OffsetX: wingOffset, ZOrder: 20, Visible: true,
		}
	case -2:
		if total < 4 {
			return CarouselSlotPose{}
		}
		return CarouselSlotPose{
			Role: SlotRearLeft, RelStep: -2, Scale: CarouselRearScale,
			WidthPX: CarouselRearWidthPX, OffsetX: -rearOffset, ZOrder: 10, Visible: true,
		}
	case 2:
		if total < 4 {
			return CarouselSlotPose{}
		}
		return CarouselSlotPose{
			Role: SlotRearRight, RelStep: 2, Scale: CarouselRearScale,
			WidthPX: CarouselRearWidthPX, OffsetX: rearOffset, ZOrder: 10, Visible: true,
		}
	default:
		return CarouselSlotPose{RelStep: diff}
	}
}
