"""Restore faces in one photo at its original display dimensions."""
import argparse
import os
from pathlib import Path

import cv2
import numpy as np
import torch
from PIL import Image, ImageOps
from torchvision.transforms.functional import normalize

from basicsr.utils import img2tensor, tensor2img
from basicsr.utils.download_util import load_file_from_url
from basicsr.utils.registry import ARCH_REGISTRY
from facelib.utils.face_restoration_helper import FaceRestoreHelper


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('input', type=Path)
    parser.add_argument('-o', '--output', type=Path, required=True)
    parser.add_argument('--fidelity', type=float, required=True)
    args = parser.parse_args()
    if not 0 <= args.fidelity <= 1:
        parser.error('Fidelity harus antara 0 dan 1.')
    if not torch.cuda.is_available():
        raise RuntimeError('CUDA tidak tersedia.')

    with Image.open(args.input) as source:
        if source.format not in ('JPEG', 'PNG', 'WEBP'):
            raise SystemExit(f'Format foto {source.format} tidak didukung. Gunakan JPG, PNG, atau WebP.')
        photo = ImageOps.exif_transpose(source).convert('RGBA')
    frame = cv2.cvtColor(np.asarray(photo), cv2.COLOR_RGBA2BGR)
    # Upstream weight paths are relative to the project directory.
    Path('/weights/codeformer').mkdir(exist_ok=True)
    os.chdir(Path(__file__).resolve().parent)
    device = torch.device('cuda')
    helper = FaceRestoreHelper(1, use_parse=True, device=device)
    helper.read_image(frame)
    with torch.inference_mode():
        count = helper.get_face_landmarks_5(resize=640, eye_dist_threshold=5)
        if not count:
            print('Tidak ada wajah yang terdeteksi.')
            return
        print(f'{count} wajah terdeteksi.')
        helper.align_warp_face()
        weights = load_file_from_url(
            'https://github.com/sczhou/CodeFormer/releases/download/v0.1.0/codeformer.pth',
            model_dir='weights/CodeFormer')
        model = ARCH_REGISTRY.get('CodeFormer')(
            dim_embd=512, codebook_size=1024, n_head=8, n_layers=9,
            connect_list=['32', '64', '128', '256']).to(device)
        model.load_state_dict(torch.load(weights, map_location='cpu', weights_only=True)['params_ema'])
        model.eval()
        for crop in helper.cropped_faces:
            tensor = img2tensor(crop / 255., bgr2rgb=True, float32=True)
            normalize(tensor, (0.5,) * 3, (0.5,) * 3, inplace=True)
            output = model(tensor.unsqueeze(0).to(device), w=args.fidelity, adain=True)[0]
            helper.add_restored_face(tensor2img(output, rgb2bgr=True, min_max=(-1, 1)), crop)
        helper.get_inverse_affine(None)
        restored = helper.paste_faces_to_input_image()

    if restored.shape[:2] != frame.shape[:2]:
        restored = cv2.resize(restored, photo.size, interpolation=cv2.INTER_AREA)
    result = Image.fromarray(cv2.cvtColor(restored, cv2.COLOR_BGR2RGB))
    if photo.getextrema()[3][0] < 255:
        result.putalpha(photo.getchannel('A'))
    result.save(args.output)


if __name__ == '__main__':
    main()
