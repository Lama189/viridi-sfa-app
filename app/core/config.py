from functools import lru_cache

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    database_url: str = ""
    redis_url: str = ""
    rabbitmq_url: str = "amqp://guest:123@localhost:5672/"
    secret_key: str = ""
    invite_code_secret_key: str = ""
    telegram_bot_token: str = ""
    b2c_service_api_key: str = ""

    debug: bool = False
    algorithm: str = "HS256"
    access_token_expire_minutes: int = 15
    refresh_token_expire_days: int = 30

    minio_endpoint: str = "localhost:9000"
    minio_access_key: str = ""
    minio_secret_key: str = ""
    minio_secure: bool = False

    firebase_credentials_path: str | None = None
    min_delivery_days_offset: int = 1
    cors_origins: list[str] = ["*"]

    model_config = SettingsConfigDict(
        env_file=".env",
        env_file_encoding="utf-8",
        extra="ignore",
    )


class RouteScheluderWorkerConfig:
    day_of_week = "sun"
    hour = 23
    minute = 0


@lru_cache
def get_settings() -> Settings:
    return Settings()


@lru_cache
def get_scheluder_worker_config() -> RouteScheluderWorkerConfig:
    return RouteScheluderWorkerConfig()
