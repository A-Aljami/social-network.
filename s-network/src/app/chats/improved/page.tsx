"use client";

import React, { useState, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Send, Loader2, Users, ArrowLeft, MoreVertical } from 'lucide-react';

interface User {
  id: number;
  first_name: string;
  last_name: string;
  nickname?: string;
  email: string;
}

interface Message {
  id?: number;
  content: string;
  sender_id: number;
  sender_name?: string;
  recipient_id: number;
  timestamp: string | Date;
  is_read?: boolean;
  type?: string;
  pending?: boolean;
  failed?: boolean;
  delivered?: boolean;
}

export default function ImprovedChatPage() {
  // Get URL parameters
  const searchParams = useSearchParams();
  const userId = searchParams.get('userId');
  
  // State variables
  const [users, setUsers] = useState<User[]>([]);
  const [currentUser, setCurrentUser] = useState<{id: number, name: string} | null>(null);
  const [selectedUser, setSelectedUser] = useState<User | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [filteredMessages, setFilteredMessages] = useState<Message[]>([]);
  const [newMessage, setNewMessage] = useState("");
  const [isLoading, setIsLoading] = useState(true);
  const [isConnected, setIsConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [typingUsers, setTypingUsers] = useState<{[key: number]: {timestamp: number}}>({});
  const [showUsersList, setShowUsersList] = useState(true);
  const [activeSection, setActiveSection] = useState<"chats" | "users">("chats");
  const [unreadCounts, setUnreadCounts] = useState<{[key: number]: number}>({});
  const [lastMessages, setLastMessages] = useState<{[key: number]: {message: string, timestamp: Date}}>({});
  
  // Refs
  const wsRef = useRef<WebSocket | null>(null);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);
  const typingTimeoutRef = useRef<NodeJS.Timeout | null>(null);
  const router = useRouter();
  
  // Check authentication on mount
  useEffect(() => {
    checkAuth();
  }, []);
  
  // Auto-scroll when messages change
  useEffect(() => {
    scrollToBottom();
  }, [filteredMessages]);
  
  // Connect to WebSocket when user is authenticated
  useEffect(() => {
    if (currentUser) {
      connectWebSocket();
      fetchUsers();
    }
    
    return () => {
      // Clean up WebSocket connection on unmount
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, [currentUser]);
  
  // Fetch messages when a user is selected
  useEffect(() => {
    if (selectedUser) {
      fetchMessages(selectedUser.id);
      
      // On mobile, hide user list when a user is selected
      if (window.innerWidth < 768) {
        setShowUsersList(false);
      }
      
      // Clear unread count for selected user
      setUnreadCounts(prev => ({
        ...prev,
        [selectedUser.id]: 0
      }));
    }
  }, [selectedUser]);
  
  // Filter messages for the selected user
  useEffect(() => {
    if (!selectedUser || !currentUser) {
      setFilteredMessages([]);
      return;
    }
    
    const filtered = messages.filter(msg => 
      (msg.sender_id === selectedUser.id && msg.recipient_id === currentUser.id) || 
      (msg.sender_id === currentUser.id && msg.recipient_id === selectedUser.id)
    );
    
    // Sort messages by timestamp
    filtered.sort((a, b) => {
      const dateA = new Date(a.timestamp);
      const dateB = new Date(b.timestamp);
      return dateA.getTime() - dateB.getTime();
    });
    
    console.log(`Filtered ${filtered.length} messages for conversation with user ${selectedUser.id}`);
    setFilteredMessages(filtered);
    
    // Mark any unread messages as read
    filtered.forEach(msg => {
      if (msg.sender_id === selectedUser.id && !msg.is_read && msg.id) {
        markMessageAsRead(msg.id);
      }
    });
  }, [selectedUser, messages, currentUser]);
  
  // Update last messages and unread counts for all users based on messages
  useEffect(() => {
    if (!currentUser || messages.length === 0) return;
    
    const newLastMessages: {[key: number]: {message: string, timestamp: Date}} = {};
    const newUnreadCounts: {[key: number]: number} = {...unreadCounts};
    
    // Group messages by other user ID (either sender or recipient)
    const userMessages: {[key: number]: Message[]} = {};
    
    messages.forEach(msg => {
      const otherUserId = msg.sender_id === currentUser.id ? msg.recipient_id : msg.sender_id;
      
      if (!userMessages[otherUserId]) {
        userMessages[otherUserId] = [];
      }
      userMessages[otherUserId].push(msg);
      
      // Count unread messages if not from current user and not already read
      if (msg.sender_id !== currentUser.id && !msg.is_read) {
        if (selectedUser && selectedUser.id === msg.sender_id) {
          // Don't count for active conversation
          return;
        }
        newUnreadCounts[msg.sender_id] = (newUnreadCounts[msg.sender_id] || 0) + 1;
      }
    });
    
    // Find last message for each user
    Object.entries(userMessages).forEach(([userId, msgs]) => {
      if (msgs.length > 0) {
        // Sort by timestamp
        msgs.sort((a, b) => {
          const dateA = new Date(a.timestamp);
          const dateB = new Date(b.timestamp);
          return dateB.getTime() - dateA.getTime(); // Descending
        });
        
        const lastMsg = msgs[0];
        newLastMessages[parseInt(userId)] = {
          message: lastMsg.content,
          timestamp: new Date(lastMsg.timestamp)
        };
      }
    });
    
    setLastMessages(newLastMessages);
    setUnreadCounts(newUnreadCounts);
  }, [messages, currentUser, selectedUser]);
  
  // Handle typing indicator clean-up
  useEffect(() => {
    const now = Date.now();
    
    // Clean up typing indicators after 3 seconds of inactivity
    const newTypingUsers = { ...typingUsers };
    let hasChanged = false;
    
    Object.entries(typingUsers).forEach(([userId, data]) => {
      if (now - data.timestamp > 3000) {
        delete newTypingUsers[parseInt(userId)];
        hasChanged = true;
      }
    });
    
    if (hasChanged) {
      setTypingUsers(newTypingUsers);
    }
    
    // Set up interval to check typing status
    const interval = setInterval(() => {
      const now = Date.now();
      
      setTypingUsers(prev => {
        const newTypingUsers = { ...prev };
        let hasChanged = false;
        
        Object.entries(prev).forEach(([userId, data]) => {
          if (now - data.timestamp > 3000) {
            delete newTypingUsers[parseInt(userId)];
            hasChanged = true;
          }
        });
        
        return hasChanged ? newTypingUsers : prev;
      });
    }, 1000);
    
    return () => clearInterval(interval);
  }, [typingUsers]);
  
  // Check if user is authenticated
  const checkAuth = async () => {
    try {
      setIsLoading(true);
      const response = await fetch("http://localhost:8080/api/auth/check", {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error("Not authenticated");
      }
      
      const data = await response.json();
      
      if (!data.authenticated) {
        router.push("/login");
        return;
      }
      
      // Store user info
      setCurrentUser({
        id: data.user_id,
        name: data.first_name || data.email
      });
      
      setIsLoading(false);
    } catch (err) {
      console.error("Auth check error:", err);
      setError("Authentication failed. Please log in again.");
      setIsLoading(false);
      router.push("/login");
    }
  };
  
  // Fetch users list
  const fetchUsers = async () => {
    try {
      const response = await fetch("http://localhost:8080/api/chat/private-messages/users", {
        credentials: "include",
      });
      
      if (!response.ok) {
        throw new Error(`Error fetching users: ${response.status}`);
      }
      
      const data = await response.json();
      console.log("Users data from API:", data);
      
      if (Array.isArray(data)) {
        setUsers(data.map(user => ({
          id: user.id,
          first_name: user.first_name || "",
          last_name: user.last_name || "",
          nickname: user.nickname || "",
          email: user.email || ""
        })));
      } else {
        throw new Error("Invalid data format: expected an array");
      }
    } catch (err) {
      console.error("Error fetching users:", err);
      setError("Failed to load users. Please try refreshing.");
    }
  };
  
  // Fetch messages for a selected user
  const fetchMessages = async (userId: number) => {
    try {
      // First, ensure we're authenticated by checking auth status
      const authCheck = await fetch("http://localhost:8080/api/auth/check", {
        credentials: "include",
      });
      
      if (!authCheck.ok) {
        setError("Authentication failed. Please login again.");
        return;
      }
      
      const authData = await authCheck.json();
      console.log("Authentication data:", authData);
      
      // Now fetch messages with the user ID parameter and our auth cookie
      // Include both user IDs to ensure we can get messages even with auth issues
      const url = `http://localhost:8080/api/public/improved-messages?user_id=${userId}&from_user_id=${authData.user_id}`;
      console.log("Fetching messages from URL:", url);
      
      const response = await fetch(url, {
        credentials: "include",
        headers: {
          "Cache-Control": "no-cache",
          "Accept": "application/json"
        }
      });
      
      if (!response.ok) {
        console.error(`Message fetch failed with status: ${response.status}`);
        throw new Error(`Error fetching messages: ${response.status}`);
      }
      
      const data = await response.json();
      console.log("Fetched messages:", data);
      setMessages(data);
    } catch (err) {
      console.error("Error fetching messages:", err);
      setError("Failed to load messages");
    }
  };
  
  // Connect to WebSocket
  const connectWebSocket = async () => {
    if (wsRef.current) {
      wsRef.current.close();
    }
    
    try {
      // Check auth and get session info first
      const response = await fetch("http://localhost:8080/api/auth/check", {
        credentials: "include"
      });
      
      if (!response.ok) {
        setError("Authentication failed. Please try again.");
        setTimeout(connectWebSocket, 5000);
        return;
      }
      
      const authData = await response.json();
      
      // Create WebSocket connection with session ID in query parameter
      const wsUrl = `ws://localhost:8080/api/improved-messages/ws?user_id=${authData.user_id}`;
      console.log("Connecting to WebSocket URL:", wsUrl);
      wsRef.current = new WebSocket(wsUrl);
      
      wsRef.current.onopen = () => {
        console.log("WebSocket connected successfully");
        setIsConnected(true);
        setError(null);
      };
      
      wsRef.current.onclose = (event) => {
        console.log("WebSocket disconnected:", event.code, event.reason);
        setIsConnected(false);
        
        // Try to reconnect after 3 seconds
        setTimeout(connectWebSocket, 3000);
      };
      
      wsRef.current.onerror = (error) => {
        console.error("WebSocket error:", error);
        setError("Connection error. Trying to reconnect...");
      };
      
      wsRef.current.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          console.log("WebSocket message received:", data);
          
          // Handle different message types
          if (data.type === "connection_confirmed") {
            console.log("Connection confirmed:", data.message);
            // Just log it, no state update needed
          } else if (data.type === "typing") {
            console.log("Typing notification received:", data);
            // Update typing indicator
            setTypingUsers(prev => ({
              ...prev,
              [data.sender_id]: {
                timestamp: Date.now()
              }
            }));
          } else if (data.type === "message_sent") {
            // Message confirmation - update UI to show sent status
            console.log("Message sent confirmation:", data);
            
            // Update the last message with the confirmation
            setMessages(prev => {
              // Find the last pending message and update it
              const newMessages = [...prev];
              const lastIndex = newMessages.length - 1;
              
              // Start from the last message and go backwards
              for (let i = lastIndex; i >= 0; i--) {
                const msg = newMessages[i];
                if (msg.pending && msg.sender_id === currentUser?.id && msg.recipient_id === data.recipient_id) {
                  newMessages[i] = {
                    ...msg,
                    id: data.message_id,
                    timestamp: new Date(data.timestamp),
                    pending: false,
                    delivered: data.recipient_online,
                    content: data.content || msg.content // Use content from confirmation if available
                  };
                  break;
                }
              }
              
              return newMessages;
            });
          } else if (data.type === "message_read") {
            // Update message read status
            console.log("Message read confirmation:", data);
            const messageId = data.message_id;
            setMessages(prev => 
              prev.map(msg => 
                (msg.id === messageId) 
                  ? { ...msg, is_read: true } 
                  : msg
              )
            );
          } else {
            // Regular message - add to messages
            console.log("Regular message received:", data);
            if (data.sender_id && data.content) {
              const newMsg = {
                id: data.id,
                content: data.content,
                sender_id: data.sender_id,
                sender_name: data.sender_name,
                recipient_id: data.recipient_id,
                timestamp: new Date(data.timestamp || Date.now()),
                is_read: data.is_read || false,
                delivered: true
              };
              
              console.log("Processing received message:", newMsg);
              
              // Check if the message is for the current user
              if (currentUser && (
                (data.recipient_id === currentUser.id) || 
                (data.sender_id === currentUser.id)
              )) {
                // Always add the message to state if it involves the current user
                setMessages(prev => {
                  // Check if message already exists in the array (avoid duplicates)
                  const isDuplicate = prev.some(msg => 
                    msg.id === newMsg.id || 
                    (msg.content === newMsg.content && 
                     msg.sender_id === newMsg.sender_id && 
                     msg.recipient_id === newMsg.recipient_id &&
                     Math.abs(new Date(msg.timestamp).getTime() - new Date(newMsg.timestamp).getTime()) < 1000)
                  );
                  
                  if (isDuplicate) {
                    console.log("Duplicate message detected, not adding again");
                    return prev;
                  }

                  console.log("Adding new message to conversation");
                  return [...prev, newMsg];
                });
                
                // If the message is from someone else to the current user,
                // and it's currently visible (selected user matches), mark it as read
                if (data.sender_id !== currentUser.id && 
                    selectedUser && 
                    data.sender_id === selectedUser.id && 
                    !data.is_read) {
                  markMessageAsRead(data.id);
                } else if (data.sender_id !== currentUser.id) {
                  // Increment unread count for this sender
                  setUnreadCounts(prev => ({
                    ...prev,
                    [data.sender_id]: (prev[data.sender_id] || 0) + 1
                  }));
                  
                  // Play notification sound or show visual indicator
                  // You could add a sound here: new Audio('/notification.mp3').play();
                }
              } else {
                console.warn("Received message not for current user:", data);
              }
            } else {
              console.warn("Received message missing sender_id or content:", data);
            }
          }
        } catch (err) {
          console.error("Error processing WebSocket message:", err);
        }
      };
    } catch (err) {
      console.error("Error creating WebSocket:", err);
      setError("Failed to connect to chat server");
      
      // Try to reconnect after 5 seconds
      setTimeout(connectWebSocket, 5000);
    }
  };
  
  // Send a message
  const sendMessage = async () => {
    if (!newMessage.trim() || !selectedUser) {
      return;
    }
    
    const messageData = {
      content: newMessage,
      recipient_id: selectedUser.id
    };
    
    // Add message to local state for immediate feedback
    const optimisticMessage = {
      content: newMessage,
      sender_id: currentUser?.id || 0,
      sender_name: currentUser?.name || "",
      recipient_id: selectedUser.id,
      timestamp: new Date(),
      is_read: false,
      pending: true // Mark as pending until confirmed
    };
    
    setMessages(prev => [...prev, optimisticMessage]);
    setNewMessage("");
    
    // Try to send via WebSocket if connected
    if (wsRef.current && isConnected) {
      wsRef.current.send(JSON.stringify(messageData));
    } else {
      // Fallback to HTTP POST if WebSocket is disconnected
      try {
        const response = await fetch("http://localhost:8080/api/chat/improved-messages/send", {
          method: "POST",
          headers: {
            "Content-Type": "application/json"
          },
          credentials: "include",
          body: JSON.stringify(messageData)
        });
        
        if (!response.ok) {
          throw new Error("Failed to send message");
        }
        
        const data = await response.json();
        
        // Update the message with the server response data
        setMessages(prev => 
          prev.map(msg => 
            (msg === optimisticMessage) 
              ? { 
                  ...msg, 
                  id: data.id, 
                  timestamp: new Date(data.timestamp), 
                  pending: false 
                } 
              : msg
          )
        );
        
      } catch (err) {
        console.error("Error sending message via HTTP:", err);
        setError("Failed to send message. Please try again.");
        
        // Mark the message as failed
        setMessages(prev => 
          prev.map(msg => 
            (msg === optimisticMessage) 
              ? { ...msg, failed: true } 
              : msg
          )
        );
      }
    }
  };
  
  // Send typing notification
  const sendTypingNotification = () => {
    if (!wsRef.current || !isConnected || !selectedUser) {
      return;
    }
    
    // Clear any existing timeout
    if (typingTimeoutRef.current) {
      clearTimeout(typingTimeoutRef.current);
    }
    
    // Send typing notification
    const notificationData = {
      type: "typing",
      recipient_id: selectedUser.id
    };
    
    wsRef.current.send(JSON.stringify(notificationData));
    
    // Set timeout to avoid sending too many notifications
    typingTimeoutRef.current = setTimeout(() => {
      typingTimeoutRef.current = null;
    }, 2000);
  };
  
  // Handle input change with typing notification
  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setNewMessage(e.target.value);
    sendTypingNotification();
  };
  
  // Handle message submission
  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    sendMessage();
  };
  
  // Format user display name
  const formatUserName = (user: User) => {
    if (!user) return "Unknown User";
    
    if (user.first_name && user.last_name) {
      return `${user.first_name} ${user.last_name}`.trim();
    } 
    
    if (user.first_name) {
      return user.first_name;
    }
    
    if (user.last_name) {
      return user.last_name;
    }
    
    if (user.nickname) {
      return user.nickname;
    }
    
    if (user.email) {
      return user.email;
    }
    
    return `User #${user.id}`;
  };
  
  // Format message timestamp
  const formatTime = (timestamp: string | Date) => {
    const date = typeof timestamp === 'string' ? new Date(timestamp) : timestamp;
    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  };
  
  // Scroll to bottom of messages
  const scrollToBottom = () => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  };
  
  // Toggle users list on mobile
  const toggleUsersList = () => {
    setShowUsersList(!showUsersList);
  };
  
  // Mark a message as read
  const markMessageAsRead = async (messageId: number) => {
    if (!messageId) return;
    
    try {
      await fetch(`http://localhost:8080/api/chat/improved-messages/read/${messageId}`, {
        method: "POST",
        credentials: "include"
      });
    } catch (err) {
      console.error("Error marking message as read:", err);
    }
  };
  
  // Select user from URL parameter when users are loaded
  useEffect(() => {
    if (userId && users.length > 0 && !selectedUser) {
      const userIdInt = parseInt(userId);
      const userToSelect = users.find(user => user.id === userIdInt);
      if (userToSelect) {
        console.log(`Selecting user from URL parameter: ${userToSelect.first_name} (ID: ${userToSelect.id})`);
        setSelectedUser(userToSelect);
      }
    }
  }, [userId, users, selectedUser]);
  
  // Render recent chats with more information
  const renderRecentChats = () => {
    if (users.length === 0) return null;
    
    // Sort users by last message time (most recent first)
    const sortedUsers = [...users].sort((a, b) => {
      const lastMsgA = lastMessages[a.id];
      const lastMsgB = lastMessages[b.id];
      
      // If both have last messages, compare timestamps
      if (lastMsgA && lastMsgB) {
        return lastMsgB.timestamp.getTime() - lastMsgA.timestamp.getTime();
      }
      
      // If only one has a last message, that one comes first
      if (lastMsgA) return -1;
      if (lastMsgB) return 1;
      
      // If neither has a last message, sort by user ID
      return a.id - b.id;
    });
    
    return sortedUsers.map(user => (
      <li
        key={user.id}
        className={`p-2 rounded-md mb-1 cursor-pointer hover:bg-blue-50 transition-colors ${
          selectedUser?.id === user.id ? 'bg-blue-100' : ''
        }`}
        onClick={() => setSelectedUser(user)}
      >
        <div className="flex items-start justify-between w-full">
          <div className="flex items-center">
            <div className="relative">
              <div className="h-10 w-10 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                {((user.first_name && user.first_name.charAt(0)) || 
                 (user.last_name && user.last_name.charAt(0)) || 
                 (user.email && user.email.charAt(0)) || 
                 '#').toUpperCase()}
              </div>
              {unreadCounts[user.id] > 0 && (
                <div className="absolute -top-1 -right-1 bg-red-500 text-white rounded-full h-5 w-5 flex items-center justify-center text-xs">
                  {unreadCounts[user.id]}
                </div>
              )}
            </div>
            <div>
              <div className="text-sm font-medium">{formatUserName(user)}</div>
              {lastMessages[user.id] && (
                <div className="text-xs text-gray-500 max-w-[150px] truncate">
                  {lastMessages[user.id].message}
                </div>
              )}
            </div>
          </div>
          {lastMessages[user.id] && (
            <div className="text-xs text-gray-500 mt-1">
              {formatTime(lastMessages[user.id].timestamp)}
            </div>
          )}
        </div>
      </li>
    ));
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
    <div className="min-h-screen bg-gray-50 p-2 md:p-4">
      <div className="max-w-6xl mx-auto bg-white rounded-lg shadow overflow-hidden">
        <div className="flex h-[calc(100vh-2rem)]">
          {/* Users list - hidden on mobile by default */}
          <div className={`${showUsersList ? 'block' : 'hidden'} md:block w-full md:w-64 border-r bg-gray-50 overflow-y-auto`}>
            <div className="p-4 border-b bg-blue-50">
              <h2 className="text-lg font-semibold text-blue-800 flex items-center">
                <Users className="h-5 w-5 mr-2" />
                Users
                <span className="ml-2 text-xs bg-blue-500 text-white px-2 py-0.5 rounded-full">
                  Improved Chat
                </span>
              </h2>
              
              {/* Section Tabs */}
              <div className="flex mt-3 border-b border-gray-200">
                <button
                  onClick={() => setActiveSection("chats")}
                  className={`px-3 py-2 text-sm font-medium ${
                    activeSection === "chats"
                      ? "border-b-2 border-blue-500 text-blue-600"
                      : "text-gray-500 hover:text-gray-700 hover:border-gray-300"
                  }`}
                >
                  Recent Chats
                </button>
                <button
                  onClick={() => setActiveSection("users")}
                  className={`px-3 py-2 text-sm font-medium ${
                    activeSection === "users"
                      ? "border-b-2 border-blue-500 text-blue-600"
                      : "text-gray-500 hover:text-gray-700 hover:border-gray-300"
                  }`}
                >
                  All Users
                </button>
              </div>
              
              <div className="flex justify-end mt-2">
                <button 
                  onClick={fetchUsers} 
                  className="text-xs text-blue-600 hover:text-blue-800"
                >
                  Refresh List
                </button>
              </div>
            </div>
            
            <div className="p-2">
              {users.length === 0 ? (
                <div className="text-center text-gray-500 py-4">
                  <p>No users found</p>
                  <button 
                    onClick={fetchUsers} 
                    className="mt-2 px-4 py-2 bg-blue-500 text-white rounded-md hover:bg-blue-600 text-xs"
                  >
                    Try Again
                  </button>
                  
                  {/* Debug info */}
                  <div className="mt-3 text-xs text-left bg-gray-100 p-2 rounded">
                    <p className="font-medium">Debug Info:</p>
                    <p>Current user ID: {currentUser?.id || 'Not set'}</p>
                    <p>Connection status: {isConnected ? 'Connected' : 'Disconnected'}</p>
                    <p>Error: {error || 'None'}</p>
                    <p>WebSocket URL: ws://localhost:8080/api/improved-messages/ws?user_id=[authenticated user id]</p>
                    <p>API URL: http://localhost:8080/api/chat/private-messages/users</p>
                  </div>
                </div>
              ) : (
                <ul>
                  {/* Show different content based on active section */}
                  {activeSection === "users" ? (
                    // All Users tab
                    users.map(user => (
                      <li
                        key={user.id}
                        className={`p-2 rounded-md mb-1 cursor-pointer hover:bg-blue-50 transition-colors ${
                          selectedUser?.id === user.id ? 'bg-blue-100' : ''
                        }`}
                        onClick={() => setSelectedUser(user)}
                      >
                        <div className="flex items-center">
                          <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                            {((user.first_name && user.first_name.charAt(0)) || 
                             (user.last_name && user.last_name.charAt(0)) || 
                             (user.email && user.email.charAt(0)) || 
                             '#').toUpperCase()}
                          </div>
                          <div>
                            <div className="text-sm font-medium">{formatUserName(user)}</div>
                            <div className="text-xs text-gray-500">{user.email}</div>
                          </div>
                        </div>
                      </li>
                    ))
                  ) : (
                    // Recent Chats tab - use the new rendering function
                    renderRecentChats()
                  )}
                </ul>
              )}
            </div>
          </div>
          
          {/* Chat area */}
          <div className="flex-1 flex flex-col">
            {/* Header */}
            <div className="border-b p-3 bg-blue-50 flex justify-between items-center">
              <div className="flex items-center">
                {/* Mobile toggle for users list */}
                <button 
                  className="md:hidden mr-2 p-1 rounded hover:bg-blue-100 text-blue-800"
                  onClick={toggleUsersList}
                >
                  {showUsersList ? <ArrowLeft className="h-5 w-5" /> : <Users className="h-5 w-5" />}
                </button>
                
                <div>
                  <h1 className="text-xl font-semibold text-blue-800 flex items-center">
                    {selectedUser ? formatUserName(selectedUser) : "Select a user to chat"}
                    {/* Connection status indicator */}
                    <span 
                      className={`ml-2 h-2 w-2 rounded-full ${isConnected ? 'bg-green-500' : 'bg-red-500'}`}
                      title={isConnected ? 'Connected' : 'Disconnected'}
                    ></span>
                  </h1>
                  {selectedUser && typingUsers[selectedUser.id] && (
                    <p className="text-xs text-blue-600 animate-pulse">Typing...</p>
                  )}
                </div>
              </div>
              
              <div className="flex items-center">
                {/* Add Go to Regular Chat button */}
                <button
                  onClick={() => router.push('/chats')}
                  className="text-xs px-2 py-1 mr-2 bg-blue-500 text-white rounded hover:bg-blue-600"
                >
                  Regular Chat
                </button>
                
                {selectedUser && (
                  <button className="p-2 rounded-full hover:bg-blue-100">
                    <MoreVertical className="h-5 w-5 text-blue-800" />
                  </button>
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
            
            {/* Messages area */}
            <div className="flex-1 overflow-y-auto p-4 bg-gray-50">
              {!selectedUser ? (
                <div className="flex items-center justify-center h-full text-gray-400">
                  Select a user to start a conversation
                </div>
              ) : filteredMessages.length === 0 ? (
                <div className="flex items-center justify-center h-full text-gray-400">
                  No messages yet. Start a conversation with {formatUserName(selectedUser)}!
                </div>
              ) : (
                filteredMessages.map((message, index) => {
                  const isCurrentUser = message.sender_id === currentUser?.id;
                  
                  return (
                    <div
                      key={`msg-${index}`}
                      className={`flex items-start mb-4 ${
                        isCurrentUser ? "justify-end" : "justify-start"
                      }`}
                    >
                      {!isCurrentUser && (
                        <div className="h-8 w-8 rounded-full bg-blue-200 flex items-center justify-center text-blue-700 mr-2">
                          {message.sender_name ? message.sender_name.charAt(0).toUpperCase() : "?"}
                        </div>
                      )}
                      <div
                        className={`max-w-[70%] ${
                          isCurrentUser
                            ? "bg-blue-500 text-white rounded-tl-lg rounded-tr-lg rounded-bl-lg"
                            : "bg-gray-200 text-gray-800 rounded-tl-lg rounded-tr-lg rounded-br-lg"
                        } px-3 py-2 shadow-sm ${message.failed ? "opacity-70" : ""}`}
                      >
                        <div>{message.content}</div>
                        <div
                          className={`text-xs mt-1 flex items-center ${
                            isCurrentUser ? "text-blue-100" : "text-gray-500"
                          }`}
                        >
                          {formatTime(message.timestamp)}
                          {/* Status indicators for current user's messages */}
                          {isCurrentUser && (
                            <span className="ml-1 flex items-center">
                              {message.pending ? (
                                <span className="ml-1 text-xs opacity-70">•••</span>
                              ) : message.failed ? (
                                <span className="ml-1 text-red-300">!</span>
                              ) : message.delivered ? (
                                <span className="ml-1">✓</span>
                              ) : (
                                <span className="ml-1">✓</span>
                              )}
                              {message.is_read && (
                                <span className="ml-1">✓</span>
                              )}
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })
              )}
              <div ref={messagesEndRef} />
            </div>
            
            {/* Message input */}
            <div className="p-3 border-t">
              <form onSubmit={handleSubmit} className="flex gap-2">
                <input
                  type="text"
                  value={newMessage}
                  onChange={handleInputChange}
                  placeholder={selectedUser ? `Type your message to ${formatUserName(selectedUser)}...` : "Select a user first"}
                  disabled={!selectedUser || !isConnected}
                  className="flex-grow p-2 border rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
                />
                <button
                  type="submit"
                  disabled={!newMessage.trim() || !selectedUser || !isConnected}
                  className="bg-blue-500 text-white p-2 rounded-md hover:bg-blue-600 focus:outline-none focus:ring-2 focus:ring-blue-500 disabled:bg-gray-300 disabled:cursor-not-allowed"
                >
                  <Send className="h-5 w-5" />
                </button>
              </form>
              {!isConnected && (
                <p className="text-xs text-red-500 mt-1">
                  Disconnected from chat server. Trying to reconnect...
                </p>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
} 