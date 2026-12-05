FROM python:3.12-slim

WORKDIR /app

RUN pip install --no-cache-dir grpcio==1.70.0 protobuf==5.29.3 numpy==2.2.3 k-means-constrained==0.7.5

COPY gen/python /app/gen/python
COPY services/clustering_worker /app/services/clustering_worker

ENV PYTHONPATH="/app/gen/python:/app"
ENV CLUSTERING_GRPC_PORT=50051

EXPOSE 50051
CMD ["python", "services/clustering_worker/server.py"]
