#!/bin/sh
# Master: the music bed is compressed hard (it is a bed), the effects keep their transients, one limiter on the sum.
# usage: master.sh <music_gain_dB> <fx_gain_dB> <out.wav> <music_ceiling_linear>
cd "$(dirname "$0")"
ffmpeg -v error -y -i stem_music.wav -i stem_fx.wav -filter_complex \
 "[0]acompressor=threshold=0.06:ratio=5:attack=4:release=150:knee=6,volume=$1dB,alimiter=limit=$4:attack=2:release=80:level=false[m];[1]volume=$2dB[f];[m][f]amix=inputs=2:normalize=0,alimiter=limit=0.80:attack=3:release=60:level=false" \
 -ar 48000 -c:a pcm_s24le "$3"
./master.sh 17 7 mix_final.wav 0.40
