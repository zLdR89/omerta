FROM mcr.microsoft.com/playwright/python:v1.50.0-noble

WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY server.py .
RUN mkdir -p /data/profiles && chown -R pwuser:pwuser /data /app

USER pwuser
ENV PORTAL_SYNC_LISTEN_ADDR=0.0.0.0:8089
ENV PORTAL_SYNC_DATA_DIR=/data

EXPOSE 8089
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD python3 -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8089/healthz', timeout=3)"

CMD ["python3", "server.py"]
