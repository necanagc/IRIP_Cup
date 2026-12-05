import os
import signal
import socket


def main() -> None:
    port = int(os.getenv("GRPC_PORT", "50051"))
    running = True

    def handle_stop(_signum: int, _frame: object) -> None:
        nonlocal running
        running = False

    signal.signal(signal.SIGTERM, handle_stop)
    signal.signal(signal.SIGINT, handle_stop)

    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as srv:
        srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        srv.bind(("0.0.0.0", port))
        srv.listen(16)
        srv.settimeout(1.0)
        while running:
            try:
                conn, _ = srv.accept()
                conn.close()
            except TimeoutError:
                continue


if __name__ == "__main__":
    main()
