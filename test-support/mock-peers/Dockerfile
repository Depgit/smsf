FROM python:3.12-alpine

WORKDIR /app
COPY mock_peers.py .

EXPOSE 8080 8081
CMD ["python3", "-u", "mock_peers.py"]
