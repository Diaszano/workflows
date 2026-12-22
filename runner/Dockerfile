# Runner images, built locally by run.sh. Target `runner`: every host. Target `android`: hosts with /dev/kvm
# (compose.kvm.yml), the same image plus the Android emulator's system libraries.

FROM myoung34/github-runner:2.339.1-ubuntu-noble AS runner

# The android-sdk volume mounts here; an empty named volume takes this directory's owner on first use
RUN mkdir -p /home/runner/.android && chown runner:runner /home/runner/.android

FROM runner AS android

# System libraries the emulator links (GitHub-hosted runners ship them; the base image does not)
RUN apt-get update -qq \
  && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
    libx11-6 libx11-xcb1 libxcb1 libxext6 libxfixes3 libxrender1 libxcomposite1 libxcursor1 libxdamage1 \
    libxi6 libxtst6 libxrandr2 libxkbfile1 libxkbcommon0 libxkbcommon-x11-0 libgl1 libegl1 libgbm1 libdrm2 \
    libpulse0 libasound2t64 libnss3 libnspr4 libdbus-1-3 libfontconfig1 libfreetype6 libtinfo6 \
  && rm -rf /var/lib/apt/lists/*
