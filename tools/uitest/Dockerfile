FROM node:22-alpine
RUN apk add --no-cache chromium nss freetype harfbuzz ttf-freefont font-noto
ENV CHROME=/usr/bin/chromium-browser
WORKDIR /app
RUN npm install --no-audit --no-fund puppeteer-core@23
COPY uitest.mjs .
ENTRYPOINT ["node", "uitest.mjs"]
