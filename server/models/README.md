# Bundled AI models

Two ONNX models are committed in this directory. Each one is a third-party
work with its own license, not covered by the MIT license of the rest of the
repository. The container images built from `Dockerfile.mxl` do not contain
them.

## RobustVideoMatting (RVM) MobileNetV3

`rvm_mobilenetv3_fp32_fixed.onnx`: live person segmentation
(`server/gpu/segmentation_engine.go`, AI sidecar integration tests). The file
is the MobileNetV3 FP32 model with fixed input shapes and `downsample_ratio`
1.0 baked in, derived from the upstream release.

- Project: Robust High-Resolution Video Matting with Temporal Guidance
- Authors: Shanchuan Lin et al., developed at ByteDance Inc.
- Source: https://github.com/PeterL1n/RobustVideoMatting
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
- License: Apache License 2.0, the license of the upstream repository, text in
  `LICENSE-U-2-Net.txt`.

The upstream repositories publish weights in PyTorch format. Neither the
history of this repository nor the files record where the ONNX conversions
were obtained, only the upstream projects they derive from.
