from concurrent import futures
import logging
import os
from pathlib import Path
import sys
from uuid import uuid4

import grpc
import numpy as np
from k_means_constrained import KMeansConstrained

ROOT_DIR = Path(__file__).resolve().parents[2]
GEN_PYTHON_DIR = ROOT_DIR / "gen" / "python"
if str(GEN_PYTHON_DIR) not in sys.path:
    sys.path.insert(0, str(GEN_PYTHON_DIR))

from territories.v1 import clustering_pb2, clustering_pb2_grpc  # noqa: E402

logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
logger = logging.getLogger("clustering_worker")


class TerritoryClusteringServicer(clustering_pb2_grpc.TerritoryClusteringServiceServicer):
    def BuildClusters(self, request, context):
        agents_count = request.agents_count
        if agents_count <= 0:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, "agents_count must be positive")

        points = list(request.points)
        if not points:
            return clustering_pb2.BuildClustersResponse(clusters=[])

        valid_points = [
            p for p in points if p.HasField("latitude") and p.HasField("longitude")
        ]
        points_without_coords = [
            p for p in points if not (p.HasField("latitude") and p.HasField("longitude"))
        ]

        if not valid_points:
            return clustering_pb2.BuildClustersResponse(clusters=[])

        target_clusters = min(agents_count, len(valid_points))
        grouped = []

        if target_clusters == 1:
            grouped = [valid_points]
        elif len(valid_points) == target_clusters:
            grouped = [[pt] for pt in valid_points]
        else:
            coords = np.array(
                [[pt.latitude, pt.longitude] for pt in valid_points],
                dtype=np.float64,
            )
            avg_size = len(valid_points) / target_clusters
            min_size = max(1, int(avg_size * 0.7))
            max_size = max(min_size, int(np.ceil(avg_size * 1.3)))

            if min_size * target_clusters > len(valid_points):
                min_size = max(1, len(valid_points) // target_clusters)
            if max_size * target_clusters < len(valid_points):
                max_size = int(np.ceil(len(valid_points) / target_clusters))

            clf = KMeansConstrained(
                n_clusters=target_clusters,
                size_min=min_size,
                size_max=max_size,
                random_state=42,
            )
            labels = clf.fit_predict(coords)

            buckets = {i: [] for i in range(target_clusters)}
            for pt, lbl in zip(valid_points, labels):
                buckets[int(lbl)].append(pt)
            grouped = [pts for pts in buckets.values() if pts]

        clusters_out = []
        for pts in grouped:
            lat_avg = float(sum(p.latitude for p in pts) / len(pts))
            lon_avg = float(sum(p.longitude for p in pts) / len(pts))
            clusters_out.append(
                {
                    "id": str(uuid4()),
                    "centroid_lat": lat_avg,
                    "centroid_lon": lon_avg,
                    "ids": [p.id for p in pts],
                }
            )

        if points_without_coords and clusters_out:
            for idx, pt in enumerate(points_without_coords):
                clusters_out[idx % len(clusters_out)]["ids"].append(pt.id)

        return clustering_pb2.BuildClustersResponse(
            clusters=[
                clustering_pb2.TerritoryClusterOutput(
                    id=c["id"],
                    centroid_lat=c["centroid_lat"],
                    centroid_lon=c["centroid_lon"],
                    retail_point_ids=c["ids"],
                )
                for c in clusters_out
            ]
        )


def serve():
    port = os.getenv("CLUSTERING_GRPC_PORT", "50051")
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=4))
    clustering_pb2_grpc.add_TerritoryClusteringServiceServicer_to_server(
        TerritoryClusteringServicer(), server
    )
    server.add_insecure_port(f"[::]:{port}")
    logger.info("TerritoryClusteringService gRPC server listening on :%s", port)
    server.start()
    server.wait_for_termination()


if __name__ == "__main__":
    serve()
