"use client";

import React, { useState, useEffect, useRef } from "react";
import { useRouter } from "next/navigation";
import { Send, Loader2 } from 'lucide-react';

// Message interface
interface Message {
  content: string;
  sender: string;
  sender_id: number;
  timestamp: string;
}

export default function Chat() {
  // State variables
  const [messages, setMessages] = useState<Message[]>([]);
  const [newMessage, setNewMessage] = useState("");
  const [isConnected, setIsConnected] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [userId, setUserId] = useState<number | null>(null);
  const [userName, setUserName] = useState<string>("");
  const [error, setError] = useState<string | null>(null);

  // Refs
  const wsRef = useRef<WebSocket | null>(null);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);
  const router = useRouter();

  // Check authentication
  useEffect(() => {
    const checkAuth = async () => {
      try {
        const response = await fetch("http://localhost:8080/api/auth/check", {
          credentials: "include",
        });
        const data = await response.json();

        if (!data.authenticated) {
          router.push("/login");
          return;
        }

        setUserId(data.user_id);
        
        // Store first name for display if available
        if (data.first_name) {
          setUserName(data.first_name);
        }
        
        // Fetch chat history after successful authentication
        fetchChatHistory();
      } catch (err) {
        console.error("Auth check error:", err);
        setError("Failed to check authentication status");
        setIsLoading(false);
      }
    };

    checkAuth();
  }, [router]);

  // Fetch chat history
  const fetchChatHistory = async () => {
    try {
      const response = await fetch("http://localhost:8080/api/chat/messages", {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`Error fetching chat history: ${response.status}`);
      }
      
      const data = await response.json();
      setMessages(data);
      setIsLoading(false);
    } catch (err) {
      console.error("Error fetching chat history:", err);
      setError("Failed to load chat history");
      setIsLoading(false);
    }
  };

  // Connect to WebSocket when authenticated
  useEffect(() => {
    if (!userId) return;

    const connectWebSocket = () => {
      console.log("Connecting to WebSocket...");
      
      // Create WebSocket connection
      const ws = new WebSocket("ws://localhost:8080/api/ws");

      // Connection opened
      ws.onopen = () => {
        console.log("WebSocket connected");
        setIsConnected(true);
        setError(null);
      };

      // Listen for messages
      ws.onmessage = (event) => {
        try {
          const message = JSON.parse(event.data);
          console.log("Message received:", message);
          
          // Add message to state if it's not already there
          setMessages(prev => {
            // Check if message already exists to avoid duplicates
            const exists = prev.some(m => 
              m.content === message.content && 
              m.sender === message.sender && 
              m.timestamp === message.timestamp
            );
            
            if (exists) return prev;
            return [...prev, message];
          });
        } catch (err) {
          console.error("Error parsing message:", err);
        }
      };

      // Connection closed
      ws.onclose = () => {
        console.log("WebSocket disconnected");
        setIsConnected(false);
        
        // Try to reconnect after a delay
        setTimeout(connectWebSocket, 3000);
      };

      // Connection error
      ws.onerror = (error) => {
        console.error("WebSocket error:", error);
        setError("Connection error");
      };

      // Store the WebSocket reference
      wsRef.current = ws;
    };

    connectWebSocket();

    // Clean up on unmount
    return () => {
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, [userId]);

  // Scroll to bottom when messages change
  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  // Send message
  const handleSendMessage = (e: React.FormEvent) => {
    e.preventDefault();
    
    if (!newMessage.trim() || !wsRef.current || !isConnected) return;
    
    // Create message object
    const messageData = {
      content: newMessage
    };
    
    // Send message through WebSocket
    wsRef.current.send(JSON.stringify(messageData));
    
    // Clear input
    setNewMessage("");
  };

  // Format timestamp
  const formatTime = (timestamp: string) => {
    const date = new Date(timestamp);
    return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  };

  // Loading state
  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-gray-50 p-4">
      <div className="max-w-3xl mx-auto bg-white rounded-lg shadow overflow-hidden">
        {/* Header */}
        <div className="border-b p-4 bg-blue-50 flex justify-between items-center">
          <div>
            <h1 className="text-xl font-semibold text-blue-800">Chat Room</h1>
            {userName && (
              <p className="text-sm text-blue-600">Welcome, {userName}!</p>
            )}
          </div>
          <div className="text-sm">
            {isConnected ? (
              <span className="text-green-500 flex items-center">
                <span className="h-2 w-2 rounded-full bg-green-500 mr-2"></span>
                Connected
              </span>
            ) : (
              <span className="text-red-500 flex items-center">
                <span className="h-2 w-2 rounded-full bg-red-500 mr-2"></span>
                Disconnected
              </span>
            )}
          </div>
        </div>

        {/* Error message */}
        {error && (
          <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative m-4">
            <strong className="font-bold">Error: </strong>
            <span className="block sm:inline">{error}</span>
            <button 
              className="absolute top-0 bottom-0 right-0 px-4 py-3"
              onClick={() => setError(null)}
            >
              <span className="text-red-500 hover:text-red-800">×</span>
            </button>
          </div>
        )}

        {/* Messages */}
        <div className="h-[calc(100vh-240px)] overflow-y-auto p-4 bg-gray-50">
          {(!messages || messages.length === 0) ? (
            <div className="flex items-center justify-center h-full text-gray-400">
              No messages yet. Be the first to say hello!
            </div>
          ) : (
            messages.map((message, index) => {
              const isCurrentUser = message.sender_id === userId;
              const isSystem = message.sender === "System";
              
              // System message
              if (isSystem) {
                return (
                  <div key={`system-${index}`} className="text-center my-2">
                    <span className="bg-gray-100 text-gray-500 text-xs px-2 py-1 rounded-full">
                      {message.content}
                      <span className="ml-2 text-gray-400">
                        {formatTime(message.timestamp)}
                      </span>
                    </span>
                  </div>
                );
              }
              
              // User message
              return (
                <div
                  key={`msg-${index}`}
                  className={`flex items-start mb-4 ${
                    isCurrentUser ? "justify-end" : "justify-start"
                  }`}
                >
                  {!isCurrentUser && (
                    <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                      {message.sender.charAt(0).toUpperCase()}
                    </div>
                  )}
                  <div
                    className={`max-w-[70%] ${
                      isCurrentUser
                        ? "bg-blue-500 text-white rounded-tl-lg rounded-tr-lg rounded-bl-lg"
                        : "bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg"
                    } px-3 py-2 shadow-sm`}
                  >
                    {!isCurrentUser && (
                      <div className="font-semibold text-xs mb-1">{message.sender}</div>
                    )}
                    <div>{message.content}</div>
                    <div
                      className={`text-xs mt-1 ${
                        isCurrentUser ? "text-blue-100" : "text-gray-500"
                      }`}
                    >
                      {formatTime(message.timestamp)}
                    </div>
                  </div>
                </div>
              );
            })
          )}
          <div ref={messagesEndRef} />
        </div>

        {/* Message input */}
        <div className="p-4 border-t">
          <form onSubmit={handleSendMessage} className="flex gap-2">
            <input
              type="text"
              value={newMessage}
              onChange={(e) => setNewMessage(e.target.value)}
              placeholder="Type your message..."
              disabled={!isConnected}
              className="flex-grow p-2 border rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
            <button
              type="submit"
              disabled={!isConnected || !newMessage.trim()}
              className="bg-blue-500 text-white p-2 rounded-md hover:bg-blue-600 focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:bg-gray-300 disabled:cursor-not-allowed"
            >
              <Send className="h-5 w-5" />
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}