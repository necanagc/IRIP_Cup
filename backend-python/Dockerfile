FROM python:3.13-slim-bookworm

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /app

RUN useradd --create-home --shell /usr/sbin/nologin app

COPY backend-python/requirements.txt ./requirements.txt
RUN pip install --no-cache-dir -r requirements.txt

COPY contracts/proto/ml.proto /tmp/ml.proto
RUN python -m grpc_tools.protoc -I /tmp \
    --python_out=/app --grpc_python_out=/app /tmp/ml.proto

COPY backend-python/app ./app
COPY backend-python/training/__init__.py backend-python/training/features.py ./training/

USER app

EXPOSE 50051

CMD ["python", "-m", "app.main"]
