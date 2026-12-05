use std::collections::HashMap;
use std::net::SocketAddr;
use std::sync::{Arc, Mutex};

use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::{TcpListener, TcpStream};
use tokio::sync::mpsc;

const MAX_PEERS: usize = 3;
const BIND_ADDR: &str = "127.0.0.1:8080";

type PeerMap = Arc<Mutex<HashMap<SocketAddr, mpsc::UnboundedSender<String>>>>;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let listener = TcpListener::bind(BIND_ADDR).await?;
    run_server(listener, MAX_PEERS).await?;
    Ok(())
}

async fn run_server(listener: TcpListener, max_peers: usize) -> std::io::Result<()> {
    let peers: PeerMap = Arc::new(Mutex::new(HashMap::new()));
    println!(
        "P2P node listening on {} (max peers: {})",
        listener.local_addr()?,
        max_peers
    );

    loop {
        let (socket, addr) = listener.accept().await?;
        let peers_clone = Arc::clone(&peers);
        tokio::spawn(async move {
            handle_connection(socket, addr, peers_clone, max_peers).await;
        });
    }
}

async fn handle_connection(
    mut socket: TcpStream,
    addr: SocketAddr,
    peers: PeerMap,
    max_peers: usize,
) {
    let (tx, mut rx) = mpsc::unbounded_channel::<String>();

    let accepted = {
        let mut map = peers.lock().unwrap();
        if map.len() >= max_peers {
            false
        } else {
            map.insert(addr, tx);
            println!(
                "Peer connected: {} (active: {}/{})",
                addr,
                map.len(),
                max_peers
            );
            true
        }
    };

    if !accepted {
        println!("Rejected {}: network is full (limit {})", addr, max_peers);
        let _ = socket.write_all(b"Network is full\n").await;
        let _ = socket.shutdown().await;
        return;
    }

    let (reader, mut writer) = socket.into_split();
    let write_task = tokio::spawn(async move {
        while let Some(msg) = rx.recv().await {
            if writer.write_all(msg.as_bytes()).await.is_err() {
                break;
            }
        }
    });

    let mut lines = BufReader::new(reader);
    let mut line = String::new();

    loop {
        line.clear();
        match lines.read_line(&mut line).await {
            Ok(0) => {
                println!("Peer disconnected: {}", addr);
                break;
            }
            Ok(_) => {
                let text = line.trim_end_matches(&['\r', '\n'][..]);
                if text.is_empty() {
                    continue;
                }
                println!("[{}] {}", addr, text);
                let msg = format!("[{}] {}\n", addr, text);
                let map = peers.lock().unwrap();
                for (&peer_addr, peer_tx) in map.iter() {
                    if peer_addr != addr {
                        let _ = peer_tx.send(msg.clone());
                    }
                }
            }
            Err(e) => {
                eprintln!("Read error from {}: {}", addr, e);
                break;
            }
        }
    }

    write_task.abort();
    {
        let mut map = peers.lock().unwrap();
        map.remove(&addr);
        println!(
            "Peer removed: {} (active: {}/{})",
            addr,
            map.len(),
            max_peers
        );
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::Duration;
    use tokio::time::{sleep, timeout};

    #[tokio::test]
    async fn test_broadcast_and_max_peers_limit() {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        tokio::spawn(async move {
            let _ = run_server(listener, 3).await;
        });

        let c1 = TcpStream::connect(addr).await.unwrap();
        let c2 = TcpStream::connect(addr).await.unwrap();
        let c3 = TcpStream::connect(addr).await.unwrap();
        let (r1, mut w1) = c1.into_split();
        let (r2, mut w2) = c2.into_split();
        let (r3, _w3) = c3.into_split();
        sleep(Duration::from_millis(50)).await;

        w1.write_all(b"Hello P2P!\n").await.unwrap();
        let mut br2 = BufReader::new(r2);
        let mut br3 = BufReader::new(r3);
        let mut msg2 = String::new();
        let mut msg3 = String::new();
        timeout(Duration::from_secs(1), br2.read_line(&mut msg2))
            .await
            .unwrap()
            .unwrap();
        timeout(Duration::from_secs(1), br3.read_line(&mut msg3))
            .await
            .unwrap()
            .unwrap();
        assert!(msg2.ends_with("Hello P2P!\n"), "got {msg2:?}");
        assert!(msg3.ends_with("Hello P2P!\n"), "got {msg3:?}");

        let c4 = TcpStream::connect(addr).await.unwrap();
        let mut br4 = BufReader::new(c4);
        let mut msg4 = String::new();
        timeout(Duration::from_secs(1), br4.read_line(&mut msg4))
            .await
            .unwrap()
            .unwrap();
        assert_eq!(msg4, "Network is full\n");
        let n = timeout(Duration::from_secs(1), br4.read_line(&mut msg4))
            .await
            .unwrap()
            .unwrap();
        assert_eq!(n, 0, "expected rejected socket to close");

        drop((r1, w1));
        sleep(Duration::from_millis(50)).await;

        let c5 = TcpStream::connect(addr).await.unwrap();
        let mut br5 = BufReader::new(c5);
        sleep(Duration::from_millis(50)).await;
        w2.write_all(b"After disconnect\n").await.unwrap();
        let mut msg5 = String::new();
        timeout(Duration::from_secs(1), br5.read_line(&mut msg5))
            .await
            .unwrap()
            .unwrap();
        assert!(msg5.ends_with("After disconnect\n"), "got {msg5:?}");
    }
}
