# Bundled AI models

Two ONNX models are committed in this directory. Each one is a third-party
work with its own license, not covered by the MIT license of the rest of the
repository. The container images built from `Dockerfile.mxl` do not contain
them.

## RobustVideoMatting (RVM) MobileNetV3

`rvm_mobilenetv3_fp32_fixed.onnx`: live person segmentation
(`server/gpu/segmentation_engine.go`, AI sidecar integration tests). The file
is the upstream `rvm_mobilenetv3_fp32.onnx` of release v1.0.0 with fixed input
shapes and `downsample_ratio` 1.0 baked into the graph. The weights are
unchanged.

- Project: Robust High-Resolution Video Matting with Temporal Guidance
- Authors: Shanchuan Lin et al., developed at ByteDance Inc.
- Source: https://github.com/PeterL1n/RobustVideoMatting
- Derived from:
  https://github.com/PeterL1n/RobustVideoMatting/releases/download/v1.0.0/rvm_mobilenetv3_fp32.onnx
  (MD5 `dae652b8c8269948cb4229cda0cb999e`)
- MD5 of the committed file: `8894a313cd01fa973808afeb1b50782c`
- License: GNU GPL 3.0, the license of the upstream repository, text in
  `LICENSE-RobustVideoMatting.txt`. Distributing this file, or a binary that
  ships it, falls under the GPL.

## U-2-Net (u2netp)

`u2netp.onnx`: the small U-2-Net variant (4.7 MB weights) for salient object
segmentation. The current RVM based path does not use it.

- Project: U^2-Net: Going Deeper with Nested U-Structure for Salient Object
  Detection
- Authors: Xuebin Qin, Zichen Zhang, Chenyang Huang, Masood Dehghan, Osmar R.
  Zaiane, Martin Jagersand
- Source: https://github.com/xuebinqin/U-2-Net
- Obtained from: the ONNX conversion published by rembg,
  https://github.com/danielgatis/rembg/releases/download/v0.0.0/u2netp.onnx,
  byte-identical (MD5 `8e83ca70e441ab06c318d82300c84806`)
- License: Apache License 2.0, the license of the upstream repository, text in
  `LICENSE-U-2-Net.txt`.
