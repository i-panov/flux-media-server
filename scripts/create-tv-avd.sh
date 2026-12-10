#!/usr/bin/env bash
# Создаёт AVD для Android TV из системного образа android-tv.
# Идемпотентно: существующий AVD не пересоздаётся.
#
#   scripts/create-tv-avd.sh            # AVD tv36
#   scripts/create-tv-avd.sh flux-tv    # своё имя
#
# Требуется образ:
#   sdkmanager "system-images;android-36;android-tv;x86_64"
# (в этом репозитории он лежит в .android-sdk/system-images/android-36/android-tv/x86_64)
#
# Запуск эмулятора (после создания):
#   ANDROID_SDK_ROOT=$PWD/.android-sdk .android-sdk/emulator/emulator -avd tv36 \
#     -no-window -no-snapshot -gpu swiftshader_indirect -noaudio -no-boot-anim
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SDK="${ANDROID_SDK_ROOT:-$ROOT/.android-sdk}"
IMAGE_DIR="system-images/android-36/android-tv/x86_64"
AVD="${1:-tv36}"
AVD_HOME_DIR="${ANDROID_AVD_HOME:-$HOME/.android/avd}"

if [ ! -d "$SDK/$IMAGE_DIR" ]; then
	echo "нет системного образа: $SDK/$IMAGE_DIR" >&2
	echo 'установите: sdkmanager "system-images;android-36;android-tv;x86_64"' >&2
	exit 1
fi

if [ -d "$AVD_HOME_DIR/$AVD.avd" ]; then
	echo "AVD $AVD уже существует: $AVD_HOME_DIR/$AVD.avd"
else
	mkdir -p "$AVD_HOME_DIR/$AVD.avd"
	cat > "$AVD_HOME_DIR/$AVD.ini" <<INI
avd.ini.encoding=UTF-8
path=$AVD_HOME_DIR/$AVD.avd
path.rel=avd/$AVD.avd
target=android-36
INI
	cat > "$AVD_HOME_DIR/$AVD.avd/config.ini" <<CONF
AvdId=$AVD
avd.ini.displayname=Flux TV 36
avd.ini.encoding=UTF-8
abi.type=x86_64
hw.cpu.arch=x86_64
hw.cpu.ncore=4
image.sysdir.1=$IMAGE_DIR/
tag.id=android-tv
tag.display=Android TV
tag.ids=android-tv
hw.device.name=tv_1080p
hw.device.manufacturer=Google
hw.lcd.density=320
hw.lcd.width=1920
hw.lcd.height=1080
hw.initialOrientation=landscape
hw.ramSize=2048
hw.dPad=yes
hw.keyboard=yes
hw.mainKeys=no
hw.gpu.enabled=yes
hw.gpu.mode=swiftshader_indirect
hw.audioInput=no
hw.audioOutput=no
hw.camera.back=none
hw.camera.front=none
disk.dataPartition.size=4G
fastboot.forceColdBoot=yes
PlayStore.enabled=false
showDeviceFrame=no
CONF
	echo "создан AVD $AVD ($AVD_HOME_DIR/$AVD.avd)"
fi

echo "запуск:"
echo "  ANDROID_SDK_ROOT=$SDK $SDK/emulator/emulator -avd $AVD -no-window -no-snapshot \\"
echo "    -gpu swiftshader_indirect -noaudio -no-boot-anim"
