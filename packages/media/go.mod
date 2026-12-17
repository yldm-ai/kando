module kando/packages/media

go 1.27.5

require (
	kando/packages/core v0.0.0
	kando/packages/track v0.0.0
)

replace (
	kando/packages/core => ../core
	kando/packages/track => ../track
)
